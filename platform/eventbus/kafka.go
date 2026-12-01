// Package eventbus provides infrastructure adapters. Commands must write an
// outbox row in their own transaction; only the outbox relay calls Publisher.
package eventbus

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/segmentio/kafka-go"
)

type Publisher struct{ writer *kafka.Writer }

func NewPublisher(brokers []string, topic string) *Publisher {
	return &Publisher{writer: newWriter(brokers, topic)}
}

func (p *Publisher) Publish(ctx context.Context, key string, event any) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return p.PublishRaw(ctx, key, payload)
}

// PublishRaw publishes an already encoded event. It is useful for outbox
// relays: the database payload is treated as the source of truth and is not
// decoded/re-encoded (which avoids changing number or timestamp formatting).
func (p *Publisher) PublishRaw(ctx context.Context, key string, payload []byte) error {
	if p == nil || p.writer == nil {
		return fmt.Errorf("eventbus publisher is not initialized")
	}
	if key == "" {
		return fmt.Errorf("kafka message key is required")
	}
	if len(payload) == 0 {
		return fmt.Errorf("kafka message payload is required")
	}
	return p.writer.WriteMessages(ctx, kafka.Message{Key: []byte(key), Value: payload})
}

func (p *Publisher) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}
	return p.writer.Close()
}
