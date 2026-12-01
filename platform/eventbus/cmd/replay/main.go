package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/shopclass/commerce/platform/eventbus"
)

func main() {
	brokers := strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ",")
	topic := required("DLQ_TOPIC")
	limit := 100
	if raw := os.Getenv("REPLAY_LIMIT"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	replayed, err := eventbus.ReplayDLQ(context.Background(), brokers, topic, limit)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("replayed %d messages from %s", replayed, topic)
}

func required(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s is required", key)
	}
	return value
}
