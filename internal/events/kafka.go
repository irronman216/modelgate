package events

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

// KafkaPublisher buffers RequestEvents and publishes them asynchronously to Kafka/Redpanda.
type KafkaPublisher struct {
	writer *kafka.Writer
	ch     chan RequestEvent
	logger *slog.Logger
	wg     sync.WaitGroup
	once   sync.Once
}

// NewKafkaPublisher creates an async Kafka publisher for the given brokers and topic.
func NewKafkaPublisher(brokers []string, topic string, logger *slog.Logger) *KafkaPublisher {
	if logger == nil {
		logger = slog.Default()
	}
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.LeastBytes{},
		BatchTimeout: 200 * time.Millisecond,
		RequiredAcks: kafka.RequireOne,
	}

	p := &KafkaPublisher{
		writer: w,
		ch:     make(chan RequestEvent, 4096),
		logger: logger,
	}
	p.wg.Add(1)
	go p.loop()
	return p
}

// Publish enqueues an event without blocking the caller; drops if the buffer is full.
func (p *KafkaPublisher) Publish(ev RequestEvent) {
	select {
	case p.ch <- ev:
	default:
		p.logger.Warn("kafka_event_buffer_full_dropped", "request_id", ev.RequestID)
	}
}

func (p *KafkaPublisher) loop() {
	defer p.wg.Done()
	for ev := range p.ch {
		payload, err := json.Marshal(ev)
		if err != nil {
			p.logger.Error("marshal_request_event_failed", "error", err)
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = p.writer.WriteMessages(ctx, kafka.Message{
			Key:   []byte(ev.ProjectID),
			Value: payload,
			Time:  time.Now().UTC(),
		})
		cancel()
		if err != nil {
			p.logger.Error("kafka_write_failed", "request_id", ev.RequestID, "error", err)
		}
	}
}

// Close flushes pending events and closes the underlying Kafka writer.
func (p *KafkaPublisher) Close() error {
	var err error
	p.once.Do(func() {
		close(p.ch)
		p.wg.Wait()
		err = p.writer.Close()
	})
	return err
}
