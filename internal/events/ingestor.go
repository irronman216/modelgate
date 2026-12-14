package events

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
)

// Sink writes batches of RequestEvents to ClickHouse.
type Sink interface {
	InsertBatch(ctx context.Context, batch []RequestEvent) error
}

// DLQWriter writes failed or malformed messages to a dead-letter topic.
type DLQWriter interface {
	WriteDLQ(ctx context.Context, raw []byte, reason string) error
}

// ClickHouseSink inserts RequestEvents into ClickHouse via its HTTP JSONEachRow interface.
type ClickHouseSink struct {
	baseURL    string
	database   string
	httpClient *http.Client
	maxRetries int
}

// NewClickHouseSink creates a ClickHouse HTTP batch sink.
func NewClickHouseSink(baseURL, database string) *ClickHouseSink {
	if strings.TrimSpace(database) == "" {
		database = "modelgate"
	}
	return &ClickHouseSink{
		baseURL:  strings.TrimRight(baseURL, "/"),
		database: database,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		maxRetries: 3,
	}
}

// InsertBatch writes a slice of RequestEvents as NDJSON to ClickHouse with retries.
func (s *ClickHouseSink) InsertBatch(ctx context.Context, batch []RequestEvent) error {
	if len(batch) == 0 {
		return nil
	}

	var buf bytes.Buffer
	for _, ev := range batch {
		line, err := json.Marshal(ev)
		if err != nil {
			return fmt.Errorf("marshal event: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}

	query := fmt.Sprintf("INSERT INTO %s.llm_requests FORMAT JSONEachRow", s.database)
	endpoint := fmt.Sprintf("%s/?query=%s", s.baseURL, url.QueryEscape(query))

	var lastErr error
	for attempt := 0; attempt < s.maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf.Bytes()))
		if err != nil {
			return fmt.Errorf("create clickhouse request: %w", err)
		}
		req.Header.Set("Content-Type", "application/x-ndjson")

		resp, err := s.httpClient.Do(req)
		if err == nil {
			respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			if resp.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("clickhouse status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		} else {
			lastErr = err
		}

		if attempt < s.maxRetries-1 && ctx.Err() == nil {
			select {
			case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return fmt.Errorf("clickhouse insert failed after %d attempts: %w", s.maxRetries, lastErr)
}

// KafkaDLQWriter publishes failed raw payloads to a Kafka dead-letter topic.
type KafkaDLQWriter struct {
	writer *kafka.Writer
}

// NewKafkaDLQWriter creates a KafkaDLQWriter for the given brokers and DLQ topic.
func NewKafkaDLQWriter(brokers []string, topic string) *KafkaDLQWriter {
	return &KafkaDLQWriter{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(brokers...),
			Topic:        topic,
			Balancer:     &kafka.LeastBytes{},
			RequiredAcks: kafka.RequireOne,
		},
	}
}

// WriteDLQ writes a failed message with an error reason header to the DLQ topic.
func (d *KafkaDLQWriter) WriteDLQ(ctx context.Context, raw []byte, reason string) error {
	return d.writer.WriteMessages(ctx, kafka.Message{
		Value: raw,
		Headers: []kafka.Header{
			{Key: "dlq_reason", Value: []byte(reason)},
		},
		Time: time.Now().UTC(),
	})
}

// Close closes the underlying Kafka DLQ writer.
func (d *KafkaDLQWriter) Close() error {
	return d.writer.Close()
}

// BatchProcessor collects RequestEvents and flushes them in batches to ClickHouse.
type BatchProcessor struct {
	sink      Sink
	dlq       DLQWriter
	batchSize int
	buf       []RequestEvent
	rawBuf    [][]byte
	logger    *slog.Logger
}

// NewBatchProcessor creates a BatchProcessor with the given batch size.
func NewBatchProcessor(sink Sink, dlq DLQWriter, batchSize int, logger *slog.Logger) *BatchProcessor {
	if batchSize <= 0 {
		batchSize = 1000
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &BatchProcessor{
		sink:      sink,
		dlq:       dlq,
		batchSize: batchSize,
		buf:       make([]RequestEvent, 0, batchSize),
		rawBuf:    make([][]byte, 0, batchSize),
		logger:    logger,
	}
}

// Add parses a raw Kafka message and buffers it, routing malformed JSON to DLQ.
// Returns true if the buffer reached batchSize and was flushed.
func (bp *BatchProcessor) Add(ctx context.Context, raw []byte) error {
	var ev RequestEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		bp.logger.Warn("malformed_event_routed_to_dlq", "error", err)
		if bp.dlq != nil {
			_ = bp.dlq.WriteDLQ(ctx, raw, "invalid_json: "+err.Error())
		}
		return nil
	}

	bp.buf = append(bp.buf, ev)
	bp.rawBuf = append(bp.rawBuf, raw)
	if len(bp.buf) >= bp.batchSize {
		return bp.Flush(ctx)
	}
	return nil
}

// Flush writes all buffered events to ClickHouse, routing failed batches to DLQ.
func (bp *BatchProcessor) Flush(ctx context.Context) error {
	if len(bp.buf) == 0 {
		return nil
	}

	err := bp.sink.InsertBatch(ctx, bp.buf)
	if err != nil {
		bp.logger.Error("batch_insert_failed_routing_to_dlq", "count", len(bp.buf), "error", err)
		if bp.dlq != nil {
			for _, raw := range bp.rawBuf {
				_ = bp.dlq.WriteDLQ(ctx, raw, "clickhouse_insert_failed: "+err.Error())
			}
		}
	}

	bp.buf = bp.buf[:0]
	bp.rawBuf = bp.rawBuf[:0]
	return err
}
