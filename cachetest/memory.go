package cachetest

import (
	"encoding/json"
	"testing"
	"time"

	cache "github.com/faustbrian/go-cache/v4"
	cachememory "github.com/faustbrian/go-cache/v4/adapters/memory"
)

// MemoryTTL is the fresh TTL of caches built by NewMemory.
const MemoryTTL = time.Minute

// NewMemory returns a cache over a private in-memory backend for tests. Keys
// are JSON-encoded, values use the default JSON codec, entries stay fresh for
// MemoryTTL, and the system clock is used. The cache is closed by t.Cleanup.
// Construction failures stop the test with t.Fatal. Build a cache with
// cache.New directly when a test needs a fake clock or other policies.
func NewMemory[K, V any](t testing.TB) *cache.Cache[K, V] {
	t.Helper()
	backend, err := cachememory.New(cachememory.Config{
		MaxEntries: 10_000,
		MaxBytes:   64 << 20,
		Clock:      cache.SystemClock{},
	})
	if err != nil {
		t.Fatalf("cachetest: memory backend: %v", err)
	}
	keys, err := cache.NewKeySpace[K]("cachetest", "memory", 1, jsonKeyEncoder[K]{}, 256)
	if err != nil {
		t.Fatalf("cachetest: key space: %v", err)
	}
	memory, err := cache.New(cache.Config[K, V]{
		Backend: backend,
		Keys:    keys,
		TTL:     cache.TTLPolicy{TTL: MemoryTTL},
	})
	if err != nil {
		t.Fatalf("cachetest: cache: %v", err)
	}
	t.Cleanup(func() {
		if err := memory.Close(); err != nil {
			t.Errorf("cachetest: close cache: %v", err)
		}
	})
	return memory
}

type jsonKeyEncoder[K any] struct{}

func (jsonKeyEncoder[K]) EncodeKey(key K) ([]byte, error) {
	return json.Marshal(key)
}
