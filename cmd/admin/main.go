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

	"github.com/krish/modelgate/internal/admin"
	"github.com/krish/modelgate/internal/auth"
	"github.com/krish/modelgate/internal/config"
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

	var ks auth.KeyStore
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
		ks = store.NewPostgres(pool)
		logger.Info("postgres_connected")
	}

	analytics := admin.NewClickHouseReader(cfg.ClickHouseURL, cfg.ClickHouseDB)
	handler := admin.NewHandler(admin.Options{
		AdminEmail:    cfg.AdminEmail,
		AdminPassword: cfg.AdminPassword,
		JWTSecret:     cfg.AdminJWTSecret,
		GatewayURL:    cfg.GatewayURL,
		Analytics:     analytics,
		KeyStore:      ks,
	}, logger)

	srv := &http.Server{
		Addr:              ":" + cfg.AdminPort,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("modelgate_admin_api_starting",
			"port", cfg.AdminPort,
			"clickhouse_url", cfg.ClickHouseURL,
			"gateway_url", cfg.GatewayURL,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("admin_server_error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("modelgate_admin_api_shutting_down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("admin_shutdown_error", "error", err)
	}
}
