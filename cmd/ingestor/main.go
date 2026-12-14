package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/krish/modelgate/internal/config"
	"github.com/krish/modelgate/internal/events"
)

func main() {
	cfg := config.Load()

	level := slog.LevelInfo
	if cfg.LogLevel == "debug" {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	brokers := cfg.KafkaBrokers
	if len(brokers) == 0 {
		brokers = []string{"localhost:19092"}
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		GroupID:  "modelgate-ingestor",
		Topic:    cfg.KafkaTopic,
		MinBytes: 1,
		MaxBytes: 10e6,
	})
	defer reader.Close()

	dlq := events.NewKafkaDLQWriter(brokers, cfg.KafkaDLQTopic)
	defer dlq.Close()

	sink := events.NewClickHouseSink(cfg.ClickHouseURL, cfg.ClickHouseDB)
	processor := events.NewBatchProcessor(sink, dlq, 1000, logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("modelgate_ingestor_starting",
		"brokers", brokers,
		"topic", cfg.KafkaTopic,
		"dlq_topic", cfg.KafkaDLQTopic,
		"clickhouse_url", cfg.ClickHouseURL,
	)

	msgCh := make(chan kafka.Message, 1024)
	go func() {
		defer close(msgCh)
		for {
			m, err := reader.FetchMessage(ctx)
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					logger.Error("kafka_fetch_failed", "error", err)
				}
				return
			}
			select {
			case msgCh <- m:
			case <-ctx.Done():
				return
			}
		}
	}()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	var pending []kafka.Message
	commitPending := func() {
		if len(pending) == 0 {
			return
		}
		commitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := reader.CommitMessages(commitCtx, pending...); err != nil {
			logger.Error("kafka_commit_failed", "error", err)
		}
		pending = pending[:0]
	}

	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = processor.Flush(flushCtx)
			cancel()
			commitPending()
			logger.Info("modelgate_ingestor_stopped")
			return

		case <-ticker.C:
			if err := processor.Flush(ctx); err != nil {
				logger.Error("periodic_flush_failed", "error", err)
			}
			commitPending()

		case m, ok := <-msgCh:
			if !ok {
				flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = processor.Flush(flushCtx)
				cancel()
				commitPending()
				return
			}
			pending = append(pending, m)
			if err := processor.Add(ctx, m.Value); err != nil {
				logger.Error("batch_add_flush_failed", "error", err)
			}
			if len(pending) >= 1000 {
				commitPending()
			}
		}
	}
}
