// Package refresh coalesces synchronous, caller-owned loads of expiring values
// in one process. It has no backend, codec, background worker or error filtering.
// Use the parent cache package instead for cache-owned loads or shared storage.
package refresh

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"time"
)

var (
	// ErrFull means a new key could not enter because every slot was loading.
	// Existing loads are never displaced or canceled to make room.
	ErrFull = errors.New("refresh: all slots busy")
	// ErrAborted is delivered to waiters when the loader panics or exits its
	// goroutine. The leader's panic or exit is not intercepted.
	ErrAborted = errors.New("refresh: loader did not return")
	// ErrInvalidKey rejects non-reflexive or dynamically unhashable keys.
	ErrInvalidKey = errors.New("refresh: key cannot identify a reusable entry")
)

// Cache retains up to limit keys, including unfinished calls. Construct it
// with New and do not copy it. Use a separate instance for each trust boundary.
// Keys and values are held in memory without serialization, copying or erasure.
type Cache[K comparable, V any] struct {
	mu      sync.Mutex
	entries map[K]*entry[V]
	limit   int
	now     func() time.Time
}

// A loading entry has an open done channel. The leader publishes its outcome
// by closing done under mu, after which the entry is immutable.
type entry[V any] struct {
	done  chan struct{}
	value V
	until time.Time
	err   error
}

// New creates a cache for 1 to 65536 keys. The clock must be safe to call
// concurrently and must not go backwards. It is never called under a lock.
// The caller owns size limits for individual keys, values and request inputs.
func New[K comparable, V any](limit int, now func() time.Time) (*Cache[K, V], error) {
	if limit < 1 || limit > 65536 || now == nil {
		return nil, errors.New("refresh: invalid capacity or clock")
	}
	return &Cache[K, V]{entries: make(map[K]*entry[V]), limit: limit, now: now}, nil
}

// Get reuses a value strictly before its absolute deadline. On a miss the
// leader runs load synchronously with ctx, including its cancellation and
// deadline. It must bound its own work and not recurse on the same key.
// Waiters can abandon their wait via ctx without stopping the leader. A hit
// does not check cancellation. If completion races cancellation either can win.
//
// Everyone joining a load receives its exact result, even a short-lived
// success or a provider error. Only successful results with future deadlines
// are retained. The zero deadline means do not retain. Values and errors are
// shared as returned: they must be safe to share and may contain sensitive
// data. Use equivalent loaders and the full effective identity for each key.
//
// At capacity an idle entry with the earliest deadline is evicted or Get
// returns ErrFull if all keys are loading. No goroutine is started per waiter;
// callers own request concurrency limits.
func (c *Cache[K, V]) Get(ctx context.Context, key K, load func(context.Context) (V, time.Time, error)) (V, error) {
	var zero V
	if !validKey(key) {
		return zero, ErrInvalidKey
	}
	now := c.now()
	c.mu.Lock()
	if current := c.entries[key]; current != nil {
		if !current.ready() {
			c.mu.Unlock()
			return current.wait(ctx)
		}
		if current.until.After(now) {
			c.mu.Unlock()
			return current.value, nil
		}
		delete(c.entries, key)
	}
	if len(c.entries) == c.limit && !c.evict() {
		c.mu.Unlock()
		return zero, ErrFull
	}
	pending := &entry[V]{done: make(chan struct{}), err: ErrAborted}
	c.entries[key] = pending
	c.mu.Unlock()

	defer c.publish(key, pending)
	value, until, err := load(ctx)
	if err == nil && !until.IsZero() && until.After(c.now()) {
		pending.until = until
	}
	pending.value, pending.err = value, err
	return value, err
}

func validKey[K comparable](key K) bool {
	keyValue := reflect.ValueOf(key)
	if keyValue.IsValid() && !keyValue.Comparable() {
		return false
	}
	return key == key
}

func (e *entry[V]) wait(ctx context.Context) (V, error) {
	select {
	case <-e.done:
		return e.value, e.err
	case <-ctx.Done():
		var zero V
		return zero, ctx.Err()
	}
}

func (e *entry[V]) ready() bool {
	select {
	case <-e.done:
		return true
	default:
		return false
	}
}

func (c *Cache[K, V]) publish(key K, pending *entry[V]) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pending.until.IsZero() {
		delete(c.entries, key)
	}
	close(pending.done)
}

// evict runs under mu and never removes an unfinished call.
func (c *Cache[K, V]) evict() bool {
	var victim K
	var earliest time.Time
	for key, current := range c.entries {
		if current.ready() && (earliest.IsZero() || current.until.Before(earliest)) {
			victim, earliest = key, current.until
		}
	}
	if earliest.IsZero() {
		return false
	}
	delete(c.entries, victim)
	return true
}
