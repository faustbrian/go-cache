package refresh

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Pool bounds the keys retained for synchronous, caller-owned refreshes.
// Unlike Cache it admits a new key even when all other keys are busy.
// Eviction or Clear detaches a key: its current callers keep their slot,
// but later callers may start another load of that key. Limit request
// concurrency separately. Construct with NewPool and do not copy it.
type Pool[K comparable, V any] struct {
	mu             sync.Mutex
	slots          map[K]*slot[V]
	limit          int
	sequence       uint64
	now            func() time.Time
	shareTransient bool
}

type slot[V any] struct {
	sequence uint64
	pending  *attempt[V]
	retained bool
	value    V
	until    time.Time
}

// A call's result is visible only after done closes. The slot holds no
// reference to a failed or short-lived value after the load returns.
type attempt[V any] struct {
	entry[V]
	retry bool
}

// NewPool creates a pool of 1 to 65536 retained keys. Use a thread-safe,
// nondecreasing clock and isolate unrelated trust boundaries. Keys and
// values are shared without copying or erasure.
//
// When shareTransient is true, callers already waiting share a load's
// failure or uncacheable value. Otherwise they retry one at a time under
// their own contexts until a load succeeds with a reusable value.
func NewPool[K comparable, V any](limit int, now func() time.Time, shareTransient bool) (*Pool[K, V], error) {
	if limit < 1 || limit > 65536 || now == nil {
		return nil, errors.New("refresh: invalid capacity or clock")
	}
	return &Pool[K, V]{
		slots:          make(map[K]*slot[V]),
		limit:          limit,
		now:            now,
		shareTransient: shareTransient,
	}, nil
}

// Len returns the number of retained keys, including unsuccessful,
// expired and loading slots, not the number of usable values.
func (p *Pool[K, V]) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.slots)
}

// Clear detaches all keys immediately without interrupting existing calls.
func (p *Pool[K, V]) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	clear(p.slots)
}

// Get returns a reusable value or runs load synchronously under ctx.
// A zero deadline means no expiry in Pool. A nonzero deadline at or before
// completion delivers a one-use value. Failures are not cached. If the
// leader's context ends during load, its result is discarded and live
// waiters retry. Canceling a waiter never cancels the leader.
//
// Use interchangeable loaders and do not reenter Get on the same key.
// Loads must bound their own duration. A panic or Goexit releases waiters
// with ErrAborted and is not intercepted in the leader.
func (p *Pool[K, V]) Get(ctx context.Context, key K, load func(context.Context) (V, time.Time, error)) (V, error) {
	var zero V
	if !validKey(key) {
		return zero, ErrInvalidKey
	}
	var state *slot[V]
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if state == nil {
			state = p.acquire(key)
		}
		now := p.now()
		p.mu.Lock()
		if state.retained && (state.until.IsZero() || state.until.After(now)) {
			value := state.value
			p.mu.Unlock()
			return value, nil
		}
		call := state.pending
		if call == nil {
			call = &attempt[V]{entry: entry[V]{done: make(chan struct{}), err: ErrAborted}}
			state.pending = call
			state.retained = false
			state.value = zero
			p.mu.Unlock()
			return p.run(ctx, state, call, load)
		}
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-call.done:
			if !call.retry {
				return call.value, call.err
			}
		}
	}
}

func (p *Pool[K, V]) run(ctx context.Context, state *slot[V], call *attempt[V], load func(context.Context) (V, time.Time, error)) (V, error) {
	var keep bool
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if keep {
			state.value = call.value
			state.until = call.until
			state.retained = true
		}
		state.pending = nil
		close(call.done)
	}()
	value, until, err := load(ctx)
	valid := err == nil && (until.IsZero() || until.After(p.now()))
	if stopped := ctx.Err(); stopped != nil {
		var zero V
		call.retry = true
		return zero, stopped
	}
	keep = valid
	call.value, call.until, call.err = value, until, err
	call.retry = keep || !p.shareTransient
	return value, err
}

func (p *Pool[K, V]) acquire(key K) *slot[V] {
	p.mu.Lock()
	defer p.mu.Unlock()
	if current := p.slots[key]; current != nil {
		return current
	}
	if len(p.slots) == p.limit {
		var victim K
		var first *slot[V]
		for k, current := range p.slots {
			if first == nil || current.before(first) {
				victim, first = k, current
			}
		}
		delete(p.slots, victim)
	}
	p.sequence++
	state := &slot[V]{sequence: p.sequence}
	p.slots[key] = state
	return state
}

// Discard an idle key first, then an empty slot, then the earliest
// deadline. Unexpiring values sort last. Break ties by insertion order.
func (s *slot[V]) before(other *slot[V]) bool {
	if (s.pending == nil) != (other.pending == nil) {
		return s.pending == nil
	}
	if s.retained != other.retained {
		return !s.retained
	}
	if s.retained && !s.until.Equal(other.until) {
		if s.until.IsZero() || other.until.IsZero() {
			return other.until.IsZero()
		}
		return s.until.Before(other.until)
	}
	return s.sequence < other.sequence
}
