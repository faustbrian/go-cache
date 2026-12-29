package refresh

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Lookup shares synchronous reads without retaining their results. Each
// caller decides whether to Store a value after its own checks have passed.
// Use NewLookup, never copy the result and isolate unrelated trust boundaries.
// Keys, results and errors are shared without copying or erasure.
type Lookup[K comparable, V any] struct {
	mu      sync.Mutex
	records map[K]record[V]
	pending map[K]*entry[V]
	limit   int
}

type record[V any] struct {
	value V
	until time.Time
}

// NewLookup sets two independent bounds: up to limit retained records and
// up to limit distinct shared loads. The limit must be between 1 and 1,000,000.
// Callers must bound the size of each entry and overall request concurrency.
func NewLookup[K comparable, V any](limit int) (*Lookup[K, V], error) {
	if limit < 1 || limit > 1_000_000 {
		return nil, errors.New("refresh: invalid lookup capacity")
	}
	return &Lookup[K, V]{
		records: make(map[K]record[V]),
		pending: make(map[K]*entry[V]),
		limit:   limit,
	}, nil
}

// Get returns a stored value and true strictly before its deadline at the
// caller's decision time. Hits do not renew deadlines or check cancellation.
// A miss returns false, even for a follower. No loader outcome is stored.
//
// The first caller runs load synchronously with its own context. Other
// callers can leave independently or receive the same value and error, as
// with Cache.Get. At the shared-load limit new keys load directly without
// joining or displacing another call. Limit external work independently.
// Use interchangeable loaders and do not recurse on the same key.
func (l *Lookup[K, V]) Get(
	ctx context.Context,
	key K,
	at time.Time,
	load func(context.Context) (V, error),
) (V, bool, error) {
	var zero V
	if !validKey(key) {
		return zero, false, ErrInvalidKey
	}
	l.mu.Lock()
	if saved, ok := l.records[key]; ok {
		if saved.until.After(at) {
			l.mu.Unlock()
			return saved.value, true, nil
		}
		delete(l.records, key)
	}
	if call := l.pending[key]; call != nil {
		l.mu.Unlock()
		value, err := call.wait(ctx)
		return value, false, err
	}
	if len(l.pending) == l.limit {
		l.mu.Unlock()
		value, err := load(ctx)
		return value, false, err
	}
	call := &entry[V]{done: make(chan struct{}), err: ErrAborted}
	l.pending[key] = call
	l.mu.Unlock()

	defer l.finish(key, call)
	call.value, call.err = load(ctx)
	return call.value, false, call.err
}

func (l *Lookup[K, V]) finish(key K, call *entry[V]) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.pending, key)
	close(call.done)
}

// Store admits value until an absolute deadline, even when a load for the
// same key is active. It neither ends that load nor changes its result.
// The last Store wins; callers own ordering and freshness. A zero deadline
// removes the stored value. At capacity a new key displaces one record with
// the earliest deadline. Store returns ErrInvalidKey for an unusable key.
func (l *Lookup[K, V]) Store(key K, value V, until time.Time) error {
	if !validKey(key) {
		return ErrInvalidKey
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if until.IsZero() {
		delete(l.records, key)
		return nil
	}
	if _, exists := l.records[key]; !exists && len(l.records) == l.limit {
		var victim K
		var earliest time.Time
		for k, current := range l.records {
			if earliest.IsZero() || current.until.Before(earliest) {
				victim, earliest = k, current.until
			}
		}
		delete(l.records, victim)
	}
	l.records[key] = record[V]{value: value, until: until}
	return nil
}
