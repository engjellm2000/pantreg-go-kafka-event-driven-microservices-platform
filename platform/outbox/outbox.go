// Package outbox defines the transactional boundary required by every command
// service. Implementations claim records with SELECT ... FOR UPDATE SKIP LOCKED
// and mark them published only after Kafka acknowledges the write.
package outbox

import "time"

type Record struct {
	ID         string
	Topic      string
	Key        string
	Payload    []byte
	OccurredAt time.Time
}

// Store is implemented by each service's database adapter. Add inserts through
// the same transaction that changes aggregate state.
type Store interface {
	Claim(limit int) ([]Record, error)
	MarkPublished(ids []string, publishedAt time.Time) error
}
