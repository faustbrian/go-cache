package cache_test

import (
	"context"
	"errors"
	"testing"
	"time"

	cache "github.com/faustbrian/go-cache/v4"
)

func newRememberCache(t *testing.T, load cache.LoadPolicy) (*cache.Cache[string, string], *mutableClock) {
	t.Helper()
	clock := &mutableClock{now: time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)}
	remembered, err := cache.New(cache.Config[string, string]{
		Backend: newRecordingBackend(),
		Keys:    mustStringKeySpace(t),
		TTL:     cache.TTLPolicy{TTL: time.Minute, StaleFor: time.Hour},
		Clock:   clock,
		Load:    load,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = remembered.Close() })
	return remembered, clock
}

func TestRememberLoadsOnceAndCachesValue(t *testing.T) {
	t.Parallel()

	remembered, _ := newRememberCache(t, cache.LoadPolicy{})
	calls := 0
	load := func(_ context.Context, key string) (string, error) {
		calls++
		return "value:" + key, nil
	}
	for range 3 {
		value, err := remembered.Remember(context.Background(), "a", load)
		if err != nil || value != "value:a" {
			t.Fatalf("Remember() = %q, %v", value, err)
		}
	}
	if calls != 1 {
		t.Fatalf("loader calls = %d, want 1", calls)
	}
	result, err := remembered.Get(context.Background(), "a")
	if err != nil || result.State != cache.Hit || result.Value != "value:a" {
		t.Fatalf("Get() = %+v, %v", result, err)
	}
}

func TestRememberCachesZeroValueAsFound(t *testing.T) {
	t.Parallel()

	remembered, _ := newRememberCache(t, cache.LoadPolicy{})
	calls := 0
	load := func(context.Context, string) (string, error) {
		calls++
		return "", nil
	}
	for range 2 {
		if value, err := remembered.Remember(context.Background(), "empty", load); err != nil || value != "" {
			t.Fatalf("Remember() = %q, %v", value, err)
		}
	}
	if calls != 1 {
		t.Fatalf("loader calls = %d, want 1: a zero value is still found", calls)
	}
}

func TestRememberReturnsLoaderErrorsWithoutCaching(t *testing.T) {
	t.Parallel()

	remembered, _ := newRememberCache(t, cache.LoadPolicy{})
	failure := errors.New("source down")
	value, err := remembered.Remember(context.Background(), "a", func(context.Context, string) (string, error) {
		return "partial", failure
	})
	if !errors.Is(err, failure) || value != "" {
		t.Fatalf("Remember() = %q, %v; want zero value and loader error", value, err)
	}
	result, err := remembered.Get(context.Background(), "a")
	if err != nil || result.State != cache.Miss {
		t.Fatalf("Get() after failed load = %+v, %v; want miss", result, err)
	}
}

func TestRememberReturnsStaleValueWithErrorUnderStaleIfError(t *testing.T) {
	t.Parallel()

	remembered, clock := newRememberCache(t, cache.LoadPolicy{StaleIfError: true})
	if err := remembered.Set(context.Background(), "a", "old"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	clock.now = clock.now.Add(2 * time.Minute)
	failure := errors.New("source down")
	value, err := remembered.Remember(context.Background(), "a", func(context.Context, string) (string, error) {
		return "", failure
	})
	if !errors.Is(err, failure) || value != "old" {
		t.Fatalf("Remember() = %q, %v; want stale value and loader error", value, err)
	}
}

func TestRememberReturnsZeroForCachedAbsence(t *testing.T) {
	t.Parallel()

	remembered, _ := newRememberCache(t, cache.LoadPolicy{NegativeTTL: time.Minute})
	result, err := remembered.GetOrLoad(context.Background(), "absent", func(context.Context, string) (cache.LoadResult[string], error) {
		return cache.LoadResult[string]{Found: false}, nil
	})
	if err != nil || !result.Negative {
		t.Fatalf("GetOrLoad(absent) = %+v, %v; want a cached negative", result, err)
	}
	called := false
	value, err := remembered.Remember(context.Background(), "absent", func(context.Context, string) (string, error) {
		called = true
		return "loaded", nil
	})
	if err != nil || value != "" || called {
		t.Fatalf("Remember(cached absence) = %q, %v, loader called %t; want zero, nil and no load", value, err, called)
	}
}

func TestRememberRejectsNilLoader(t *testing.T) {
	t.Parallel()

	remembered, _ := newRememberCache(t, cache.LoadPolicy{})
	if _, err := remembered.Remember(context.Background(), "a", nil); !errors.Is(err, cache.ErrLoader) {
		t.Fatalf("Remember(nil) error = %v, want ErrLoader", err)
	}
}
