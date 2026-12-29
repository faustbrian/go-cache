// Package refresh_test exercises the public refresh contract.
package refresh_test

import (
	"context"
	"errors"
	"math"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/faustbrian/go-cache/v4/refresh"
)

type result struct {
	value string
	err   error
}

type failure struct{ status int }

func (*failure) Error() string { return "request rejected" }

func newCache(t *testing.T, capacity int) *refresh.Cache[string, string] {
	t.Helper()
	cache, err := refresh.New[string, string](capacity, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func unexpected(context.Context) (string, time.Time, error) {
	return "", time.Time{}, errors.New("unexpected second load")
}

func TestSharedOutcome(t *testing.T) {
	rejection := &failure{status: 429}
	for _, test := range []struct {
		name     string
		duration time.Duration
		want     result
		next     string
	}{
		{"short success", time.Second, result{value: "brief"}, "next"},
		{"fresh success", time.Minute, result{value: "warm"}, "warm"},
		{"typed error", time.Minute, result{err: rejection}, "next"},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cache := newCache(t, 1)
				ctx := t.Context()
				release := make(chan struct{})
				results := make(chan result, 2)
				go func() {
					value, err := cache.Get(ctx, "a", func(context.Context) (string, time.Time, error) {
						expires := time.Now().Add(test.duration)
						<-release
						return test.want.value, expires, test.want.err
					})
					results <- result{value, err}
				}()
				synctest.Wait()
				go func() {
					value, err := cache.Get(ctx, "a", unexpected)
					results <- result{value, err}
				}()
				synctest.Wait()
				time.Sleep(time.Second)
				close(release)
				for range 2 {
					if got := <-results; got != test.want {
						t.Fatalf("outcome = %v, want %v", got, test.want)
					}
				}
				value, err := cache.Get(ctx, "a", func(context.Context) (string, time.Time, error) {
					return "next", time.Now().Add(time.Hour), nil
				})
				want := test.next
				if err != nil || value != want {
					t.Fatalf("next = %q, %v; want %q", value, err, want)
				}
			})
		})
	}
}

func TestCancellationOwnership(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := newCache(t, 1)
		leader, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		follower, leave := context.WithCancel(t.Context())
		defer leave()
		release := make(chan struct{})
		ownerResult := make(chan error, 1)
		go func() {
			_, err := cache.Get(leader, "a", func(ctx context.Context) (string, time.Time, error) {
				if ctx != leader {
					t.Error("load context lost leader identity")
				}
				<-ctx.Done()
				<-release
				return "", time.Time{}, ctx.Err()
			})
			ownerResult <- err
		}()
		synctest.Wait()
		join := func(ctx context.Context) <-chan error {
			done := make(chan error, 1)
			go func() { _, err := cache.Get(ctx, "a", unexpected); done <- err }()
			synctest.Wait()
			return done
		}
		detached := join(follower)
		waiting := join(t.Context())
		leave()
		if err := <-detached; !errors.Is(err, context.Canceled) || leader.Err() != nil {
			t.Fatalf("cancel waiter: %v, leader %v", err, leader.Err())
		}
		cancel()
		synctest.Wait()
		select {
		case <-ownerResult:
			t.Fatal("refresh returned before loader cleanup")
		case <-waiting:
			t.Fatal("waiter returned before loader cleanup")
		default:
		}
		close(release)
		for _, out := range []<-chan error{ownerResult, waiting} {
			if err := <-out; !errors.Is(err, context.Canceled) {
				t.Fatalf("expected leader cancellation, got %v", err)
			}
		}
		if _, err := cache.Get(t.Context(), "a", fresh); err != nil {
			t.Fatal(err)
		}
	})
}

func fresh(context.Context) (string, time.Time, error) {
	return "loaded", time.Now().Add(time.Minute), nil
}

func TestExpiryAndPartitioning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := newCache(t, 2)
		ctx := t.Context()
		release := make(chan struct{})
		owner := make(chan result, 1)
		go func() {
			value, err := cache.Get(ctx, "a", func(context.Context) (string, time.Time, error) {
				<-release
				return "a", time.Now().Add(time.Minute), nil
			})
			owner <- result{value, err}
		}()
		synctest.Wait()
		if value, err := cache.Get(ctx, "b", fresh); err != nil || value != "loaded" {
			t.Fatal(value, err)
		}
		if value, err := newCache(t, 1).Get(ctx, "a", fresh); err != nil || value != "loaded" {
			t.Fatal(value, err)
		}
		time.Sleep(time.Second)
		close(release)
		if got := <-owner; got != (result{value: "a"}) {
			t.Fatal(got)
		}
		time.Sleep(time.Minute - time.Nanosecond)
		if value, err := cache.Get(ctx, "a", unexpected); err != nil || value != "a" {
			t.Fatal(value, err)
		}
		time.Sleep(time.Nanosecond)
		if value, err := cache.Get(ctx, "a", fresh); err != nil || value != "loaded" {
			t.Fatal(value, err)
		}
	})
}

func TestCapacityProtectsActiveCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := newCache(t, 1)
		ctx := t.Context()
		release := make(chan struct{})
		go func() {
			if _, err := cache.Get(ctx, "a", func(ctx context.Context) (string, time.Time, error) {
				<-release
				return fresh(ctx)
			}); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		if _, err := cache.Get(ctx, "b", unexpected); !errors.Is(err, refresh.ErrFull) {
			t.Fatal(err)
		}
		close(release)
		synctest.Wait()
		if _, err := cache.Get(ctx, "a", unexpected); err != nil {
			t.Fatal(err)
		}
		if _, err := cache.Get(ctx, "b", fresh); err != nil {
			t.Fatal(err)
		}
		if _, err := cache.Get(ctx, "a", unexpected); err == nil {
			t.Fatal("evicted entry was retained")
		}
	})
}

func TestAbandonedRefreshReleasesWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := newCache(t, 1)
		release := make(chan struct{})
		go func() {
			_, _ = cache.Get(t.Context(), "a", func(context.Context) (string, time.Time, error) {
				<-release
				runtime.Goexit()
				return fresh(t.Context())
			})
		}()
		synctest.Wait()
		waiter := make(chan error, 1)
		go func() { _, err := cache.Get(t.Context(), "a", unexpected); waiter <- err }()
		synctest.Wait()
		close(release)
		if err := <-waiter; !errors.Is(err, refresh.ErrAborted) {
			t.Fatal(err)
		}
		if _, err := cache.Get(t.Context(), "a", fresh); err != nil {
			t.Fatal(err)
		}
	})
}

func TestConstructionAndInvalidKeys(t *testing.T) {
	for _, limit := range []int{-1, 0, 65537} {
		if _, err := refresh.New[string, string](limit, time.Now); err == nil {
			t.Fatalf("invalid limit %d", limit)
		}
	}
	if _, err := refresh.New[string, string](1, nil); err == nil {
		t.Fatal("missing clock")
	}
	cache, err := refresh.New[any, string](1, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []any{[]int{1}, math.NaN()} {
		if _, err := cache.Get(t.Context(), key, unexpected); !errors.Is(err, refresh.ErrInvalidKey) {
			t.Fatal(err)
		}
	}
	if _, err := cache.Get(t.Context(), nil, fresh); err != nil {
		t.Fatal(err)
	}
}

// Shorter lifetimes can expire before an earlier admission. Retaining them
// instead of the still-useful value would send unrelated callers back upstream.
func TestEvictionUsesDeadlineNotAdmissionOrder(t *testing.T) {
	cache := newCache(t, 2)
	ctx := t.Context()
	if _, err := cache.Get(ctx, "long", fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, "short", func(context.Context) (string, time.Time, error) {
		return "short", time.Now().Add(5 * time.Second), nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, "third", fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, "long", unexpected); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, "short", unexpected); err == nil {
		t.Fatal("short entry survived capacity pressure")
	}
}

func TestNoDeadlineAndPanicDoNotPoisonKey(t *testing.T) {
	cache := newCache(t, 1)
	ctx := t.Context()
	for range 2 {
		value, err := cache.Get(ctx, "a", func(context.Context) (string, time.Time, error) {
			return "brief", time.Time{}, nil
		})
		if value != "brief" || err != nil {
			t.Fatal(value, err)
		}
		if _, err := cache.Get(ctx, "a", unexpected); err == nil {
			t.Fatal("zero deadline retained")
		}
	}
	func() {
		defer func() {
			if recover() != "provider panic" {
				t.Fatal("panic not propagated")
			}
		}()
		_, _ = cache.Get(ctx, "a", func(context.Context) (string, time.Time, error) { panic("provider panic") })
	}()
	if _, err := cache.Get(ctx, "a", fresh); err != nil {
		t.Fatal(err)
	}
}
