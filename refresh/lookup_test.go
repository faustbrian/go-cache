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

func TestLookupAdmission(t *testing.T) {
	t.Parallel()
	c, err := refresh.NewLookup[string, string](1)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Unix(100, 0)
	deadline := start.Add(5 * time.Second)
	attempts := 0
	fetch := func(context.Context) (string, error) {
		attempts++
		if attempts == 1 {
			return "not accepted", nil
		}
		return "new", nil
	}
	get := func(at time.Time, want string, hit bool) {
		t.Helper()
		value, cached, err := c.Get(t.Context(), "a", at, fetch)
		if value != want || cached != hit || err != nil {
			t.Fatalf("Get at %v = %q, %t, %v", at, value, cached, err)
		}
	}
	get(start, "not accepted", false)
	get(start, "new", false)
	if err := c.Store("a", "accepted", deadline); err != nil {
		t.Fatal(err)
	}
	get(deadline.Add(-time.Nanosecond), "accepted", true)
	get(deadline, "new", false)
	if attempts != 3 {
		t.Fatalf("loads = %d", attempts)
	}
}

func TestLookupSeparateBudgets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, err := refresh.NewLookup[string, string](1)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Now()
		if err := c.Store("saved", "ready", at.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		cause := &failure{status: 429}
		release := make(chan struct{})
		outcomes := make(chan result, 2)
		request := func() {
			v, cached, err := c.Get(t.Context(), "pending", at, func(context.Context) (string, error) {
				<-release
				return "partial", cause
			})
			if cached {
				t.Error("shared miss identified as a hit")
			}
			outcomes <- result{v, err}
		}
		go request()
		synctest.Wait()
		go request()
		synctest.Wait()
		calls := 0
		direct := func(context.Context) (string, error) {
			calls++
			return "direct", nil
		}
		if v, hit, err := c.Get(t.Context(), "saved", at, direct); v != "ready" || !hit || err != nil {
			t.Fatalf("retention displaced = %q %v %v", v, hit, err)
		}
		if v, hit, err := c.Get(t.Context(), "other", at, direct); v != "direct" || hit || err != nil || calls != 1 {
			t.Fatalf("overflow = %q %v %v", v, hit, err)
		}
		close(release)
		for range 2 {
			out := <-outcomes
			if out.value != "partial" || out.err != cause {
				t.Fatalf("unexpected shared outcome: %v", out)
			}
		}
		if v, hit, err := c.Get(t.Context(), "pending", at, direct); v != "direct" || hit || err != nil || calls != 2 {
			t.Fatalf("retry = %q %v %v", v, hit, err)
		}
	})
}

func TestLookupWaiterAndLeaderLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, err := refresh.NewLookup[string, string](1)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Now()
		leader, stop := context.WithCancel(t.Context())
		defer stop()
		follower, cancel := context.WithCancel(t.Context())
		defer cancel()
		release := make(chan struct{})
		failureCause := errors.New("cleanup finished")
		resolve := func(ctx context.Context, out chan<- error) {
			_, _, err := c.Get(ctx, "a", at, func(got context.Context) (string, error) {
				if got != leader {
					t.Error("wrong loader context")
				}
				<-got.Done()
				<-release
				return "", failureCause
			})
			out <- err
		}
		finished := make(chan error, 2)
		left := make(chan error, 1)
		go resolve(leader, finished)
		synctest.Wait()
		go resolve(follower, left)
		go resolve(t.Context(), finished)
		synctest.Wait()
		cancel()
		if err := <-left; !errors.Is(err, context.Canceled) {
			t.Fatalf("follower cancellation = %v", err)
		}
		stop()
		synctest.Wait()
		select {
		case <-finished:
			t.Fatal("load returned before cleanup")
		default:
		}
		close(release)
		for range 2 {
			if err := <-finished; err != failureCause {
				t.Fatalf("load error = %v", err)
			}
		}
	})
}

func TestLookupInvalidArguments(t *testing.T) {
	t.Parallel()
	for _, limit := range []int{-1, 0, 1000001} {
		if _, err := refresh.NewLookup[string, string](limit); err == nil {
			t.Fatalf("accepted capacity %d", limit)
		}
	}
	c, err := refresh.NewLookup[any, int](1000000)
	if err != nil {
		t.Fatal(err)
	}
	load := func(context.Context) (int, error) {
		t.Fatal("load called for invalid key")
		return 0, nil
	}
	for _, key := range []any{[]int{1}, math.NaN()} {
		if err := c.Store(key, 1, time.Now()); !errors.Is(err, refresh.ErrInvalidKey) {
			t.Fatalf("store error = %v", err)
		}
		if _, _, err := c.Get(t.Context(), key, time.Now(), load); !errors.Is(err, refresh.ErrInvalidKey) {
			t.Fatalf("invalid key error = %v", err)
		}
	}
}

func TestLookupAdmissionDuringLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, err := refresh.NewLookup[string, string](2)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		save := func(key, value string, ttl time.Duration) {
			t.Helper()
			if err := c.Store(key, value, start.Add(ttl)); err != nil {
				t.Fatal(err)
			}
		}
		assertSaved := func(key, want string, hit bool) {
			t.Helper()
			value, ok, err := c.Get(t.Context(), key, start, func(context.Context) (string, error) { return "cold", nil })
			if err != nil || value != want || ok != hit {
				t.Fatalf("Get(%q) = %q,%t,%v", key, value, ok, err)
			}
		}
		release := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			value, hit, err := c.Get(t.Context(), "a", start, func(context.Context) (string, error) {
				<-release
				return "pending", nil
			})
			if value != "pending" || hit || err != nil {
				t.Errorf("original call = %q %v %v", value, hit, err)
			}
		}()
		synctest.Wait()
		save("a", "long", time.Minute)
		assertSaved("a", "long", true)
		close(release)
		<-done
		assertSaved("a", "long", true)
		save("b", "brief", time.Second)
		save("a", "updated", time.Hour)
		assertSaved("b", "brief", true)
		save("c", "replacement", time.Minute)
		assertSaved("b", "cold", false)
		assertSaved("a", "updated", true)
		assertSaved("c", "replacement", true)
		if err := c.Store("a", "", time.Time{}); err != nil {
			t.Fatal(err)
		}
		assertSaved("a", "cold", false)
	})
}

func TestLookupAbandonedLeader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, err := refresh.NewLookup[string, string](1)
		if err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		never := func(context.Context) (string, error) {
			<-release
			runtime.Goexit()
			return "", nil
		}
		go func() { _, _, _ = c.Get(t.Context(), "key", time.Now(), never) }()
		synctest.Wait()
		waiter := make(chan error, 1)
		go func() {
			_, _, err := c.Get(t.Context(), "key", time.Now(), never)
			waiter <- err
		}()
		synctest.Wait()
		close(release)
		if err := <-waiter; !errors.Is(err, refresh.ErrAborted) {
			t.Fatalf("abandoned caller = %v", err)
		}
		value, hit, err := c.Get(t.Context(), "key", time.Now(), func(context.Context) (string, error) { return "fresh", nil })
		if err != nil || hit || value != "fresh" {
			t.Fatalf("next caller = %q, %t, %v", value, hit, err)
		}
	})
}
