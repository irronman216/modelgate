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

	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/config"
	"github.com/krish/modelgate/internal/gateway"
	"github.com/krish/modelgate/internal/providers"
	"github.com/krish/modelgate/internal/providers/gemini"
	"github.com/krish/modelgate/internal/providers/ollama"
	"github.com/krish/modelgate/internal/providers/openai"
	"github.com/krish/modelgate/internal/store"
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

	var authStore auth.KeyStore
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
		logger.Info("postgres_connected")
	} else {
		logger.Warn("database_url_not_set_auth_disabled")
	}

	providersMap := map[string]providers.Provider{
		"ollama": ollama.New(cfg.OllamaBaseURL, cfg.OllamaDefaultModel),
		"openai": openai.New(cfg.OpenAIAPIKey, ""),
		"gemini": gemini.New(cfg.GeminiAPIKey, ""),
	}

	handler := gateway.NewHandler(providersMap, authStore, logger)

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
