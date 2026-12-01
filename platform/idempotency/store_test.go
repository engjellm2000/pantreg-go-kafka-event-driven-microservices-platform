package idempotency

import "testing"

func TestHashIsStableAndDistinct(t *testing.T) {
	first := Hash([]byte(`{"quantity":1,"productId":"p1"}`))
	same := Hash([]byte(`{"quantity":1,"productId":"p1"}`))
	different := Hash([]byte(`{"quantity":2,"productId":"p1"}`))

	if first != same {
		t.Fatal("identical request bodies must produce the same hash")
	}
	if first == different {
		t.Fatal("different request bodies must produce different hashes")
	}
}
