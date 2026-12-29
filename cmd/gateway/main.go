package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/budget"
	"github.com/krish/modelgate/internal/cache"
	"github.com/krish/modelgate/internal/config"
	"github.com/krish/modelgate/internal/events"
	"github.com/krish/modelgate/internal/gateway"
	"github.com/krish/modelgate/internal/pricing"
	"github.com/krish/modelgate/internal/providers"
	"github.com/krish/modelgate/internal/providers/gemini"
	"github.com/krish/modelgate/internal/providers/ollama"
	"github.com/krish/modelgate/internal/providers/openai"
	"github.com/krish/modelgate/internal/ratelimit"
	"github.com/krish/modelgate/internal/router"
	"github.com/krish/modelgate/internal/store"
	"github.com/krish/modelgate/internal/telemetry"
)

func main() {
	cfg := config.Load()

	level := slog.LevelInfo
	if cfg.LogLevel == "debug" {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	calc := pricing.NewCalculator()

	var authStore auth.KeyStore
	var semanticCache cache.SemanticCache
	if cfg.DatabaseURL != "" {
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Error("postgres_connect_failed", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		if err := pool.Ping(ctx); err != nil {
			logger.Error("postgres_ping_failed", "error", err)
			os.Exit(1)
		}
		authStore = store.NewPostgres(pool)
		semanticCache = cache.NewPostgresSemantic(pool, cache.NewOllamaEmbedder(cfg.OllamaBaseURL, "nomic-embed-text"), cache.DefaultSimilarityThreshold)
		if err := calc.LoadFromPostgres(ctx, pool); err != nil {
			logger.Warn("pricing_load_failed_using_defaults", "error", err)
		}
		logger.Info("postgres_connected")
	} else {
		logger.Warn("database_url_not_set_auth_disabled")
	}

	var limiter ratelimit.Limiter
	var budgets budget.Tracker
	var exactCache cache.ExactCache

	if cfg.RedisAddr != "" {
		rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if err := rdb.Ping(ctx).Err(); err != nil {
			logger.Error("redis_ping_failed", "error", err)
			os.Exit(1)
		}
		defer rdb.Close()
		limiter = ratelimit.NewRedis(rdb)
		budgets = budget.NewRedis(rdb)
		exactCache = cache.NewRedisExact(rdb)
		logger.Info("redis_connected", "addr", cfg.RedisAddr)
	} else {
		limiter = ratelimit.NewMemory()
		budgets = budget.NewMemory()
		exactCache = cache.NewMemoryExact()
		logger.Warn("redis_addr_not_set_using_memory_fallback")
	}

	providersMap := map[string]providers.Provider{
		"ollama": ollama.New(cfg.OllamaBaseURL, cfg.OllamaDefaultModel),
		"openai": openai.New(cfg.OpenAIAPIKey, ""),
		"gemini": gemini.New(cfg.GeminiAPIKey, ""),
	}

	var pub events.Publisher = events.NoopPublisher{}
	if len(cfg.KafkaBrokers) > 0 {
		kp := events.NewKafkaPublisher(cfg.KafkaBrokers, cfg.KafkaTopic, logger)
		defer kp.Close()
		pub = kp
		logger.Info("kafka_publisher_enabled", "brokers", cfg.KafkaBrokers, "topic", cfg.KafkaTopic)
	}

	var alerts events.AlertNotifier
	if cfg.AlertWebhookURL != "" {
		alerts = events.NewWebhookNotifier(cfg.AlertWebhookURL, time.Minute)
		logger.Info("webhook_alerts_enabled")
	}

	rtr := router.New(providersMap)
	handler := gateway.NewHandler(providersMap, gateway.Options{
		AuthStore:     authStore,
		Limiter:       limiter,
		Budgets:       budgets,
		ExactCache:    exactCache,
		SemanticCache: semanticCache,
		Pricing:       calc,
		Router:        rtr,
		Publisher:     pub,
		Metrics:       telemetry.NewMetrics(),
		Alerts:        alerts,
		RedactPII:     cfg.RedactPII,
	}, logger)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("modelgate_gateway_starting",
			"port", cfg.Port,
			"ollama_url", cfg.OllamaBaseURL,
			"openai_configured", cfg.OpenAIAPIKey != "",
			"gemini_configured", cfg.GeminiAPIKey != "",
			"auth_enabled", authStore != nil,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("modelgate_gateway_shutting_down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown_error", "error", err)
	}
}
