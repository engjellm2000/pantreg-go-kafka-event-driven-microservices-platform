package observability

import (
	"sync"
	"sync/atomic"
	"time"
)

var dlqMessagesPublished atomic.Uint64

func RecordDLQMessagePublished() {
	dlqMessagesPublished.Add(1)
}

func DLQMessagesPublished() uint64 {
	return dlqMessagesPublished.Load()
}

var consumerRetries atomic.Uint64

// RecordConsumerRetry counts transient handler failures that will be retried.
func RecordConsumerRetry() { consumerRetries.Add(1) }

// ConsumerRetries returns the process-local transient retry count.
func ConsumerRetries() uint64 { return consumerRetries.Load() }

// ConsumerStats accumulates per consumer group: messages handled, seconds
// spent in handlers, and seconds between the broker accepting a message and
// its handler starting (delivery delay, which includes queueing behind
// earlier messages on the same partition).
type ConsumerStats struct {
	Handled        uint64
	HandlerSeconds float64
	DelaySeconds   float64
}

var (
	consumerStatsMu sync.Mutex
	consumerStats   = map[string]*ConsumerStats{}
)

func RecordConsumed(group string, delay, handler time.Duration) {
	consumerStatsMu.Lock()
	defer consumerStatsMu.Unlock()
	stats, ok := consumerStats[group]
	if !ok {
		stats = &ConsumerStats{}
		consumerStats[group] = stats
	}
	stats.Handled++
	stats.HandlerSeconds += handler.Seconds()
	if delay > 0 {
		stats.DelaySeconds += delay.Seconds()
	}
}

// ConsumerStatsSnapshot returns a copy keyed by consumer group.
func ConsumerStatsSnapshot() map[string]ConsumerStats {
	consumerStatsMu.Lock()
	defer consumerStatsMu.Unlock()
	out := make(map[string]ConsumerStats, len(consumerStats))
	for group, stats := range consumerStats {
		out[group] = *stats
	}
	return out
}

var batchFallbacks atomic.Uint64

// RecordBatchFallback counts batches rolled back and replayed one by one.
func RecordBatchFallback() { batchFallbacks.Add(1) }

func BatchFallbacks() uint64 { return batchFallbacks.Load() }
