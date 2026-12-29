package refresh_test

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/faustbrian/go-cache/v4/refresh"
)

func TestPoolSharesOnlyEligibleOutcomes(t *testing.T) {
	t.Parallel()
	for _, share := range []bool{false, true} {
		for _, failure := range []bool{false, true} {
			name := map[bool]string{true: "share", false: "retry"}[share] + "/" + map[bool]string{true: "error", false: "brief"}[failure]
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					pool, err := refresh.NewPool[string, int](2, time.Now, share)
					if err != nil {
						t.Fatal(err)
					}
					rejected := errors.New("source refused")
					var calls int
					gate := make(chan struct{})
					load := func(context.Context) (int, time.Time, error) {
						calls++
						sequence := calls
						<-gate
						if failure {
							return 0, time.Time{}, rejected
						}
						return sequence, time.Now(), nil
					}
					request := func() <-chan int {
						result := make(chan int, 1)
						go func() {
							n, err := pool.Get(t.Context(), "shared", load)
							if failure && err != rejected || !failure && err != nil {
								t.Errorf("caller error = %v", err)
							}
							result <- n
						}()
						return result
					}
					leader := request()
					synctest.Wait()
					follower := request()
					synctest.Wait()
					if calls != 1 {
						t.Errorf("concurrent loads = %d", calls)
					}
					close(gate)
					first, second := <-leader, <-follower
					want := 2
					if share {
						want = 1
					}
					if calls != want || (!failure && (first != 1 || second != want)) {
						t.Fatalf("calls=%d, first=%d, next=%d", calls, first, second)
					}
					<-request()
					if calls != want+1 {
						t.Fatal("transient result retained")
					}
				})
			})
		}
	}
}

func TestPoolSeparatesGenerations(t *testing.T) {
	t.Parallel()
	for _, clearKey := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			pool, err := refresh.NewPool[string, string](1, time.Now, true)
			if err != nil {
				t.Fatal(err)
			}
			release := make(chan struct{})
			prior := make(chan string, 1)
			go func() {
				value, err := pool.Get(t.Context(), "a", func(context.Context) (string, time.Time, error) {
					<-release
					return "old", time.Time{}, nil
				})
				if err != nil {
					t.Error(err)
				}
				prior <- value
			}()
			synctest.Wait()
			next := func(key string) {
				value, err := pool.Get(t.Context(), key, func(context.Context) (string, time.Time, error) {
					return key + "-fresh", time.Time{}, nil
				})
				if err != nil || value != key+"-fresh" || pool.Len() != 1 {
					t.Fatalf("lookup for %s: %q, %v, len %d", key, value, err, pool.Len())
				}
			}
			if clearKey {
				pool.Clear()
				if pool.Len() != 0 {
					t.Fatal("clear kept busy key")
				}
			} else {
				next("b")
			}
			next("a")
			close(release)
			if <-prior != "old" {
				t.Fatal("eviction altered an active result")
			}
			time.Sleep(365 * 24 * time.Hour)
			value, err := pool.Get(t.Context(), "a", func(context.Context) (string, time.Time, error) { return "unexpected", time.Time{}, nil })
			if err != nil || value != "a-fresh" {
				t.Fatalf("late completion changed the new value: %q %v", value, err)
			}
		})
	}
}

// A retained success should wake every live caller, but cancellation of
// the request doing the work is not a result for the next request.
func TestPoolLeaderCancellationAndFollowerDeparture(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p, err := refresh.NewPool[string, string](1, time.Now, true)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		leader := make(chan error, 1)
		go func() {
			_, err := p.Get(ctx, "one", func(active context.Context) (string, time.Time, error) {
				if active != ctx {
					t.Error("wrong leader")
				}
				<-active.Done()
				return "stale", time.Time{}, nil
			})
			leader <- err
		}()
		synctest.Wait()
		waiting, leave := context.WithCancel(t.Context())
		drop := make(chan error, 1)
		go func() {
			_, err := p.Get(waiting, "one", unexpected)
			drop <- err
		}()
		synctest.Wait()
		leave()
		if err := <-drop; !errors.Is(err, context.Canceled) {
			t.Fatalf("follower error = %v", err)
		}
		live := make(chan string, 1)
		go func() {
			value, err := p.Get(t.Context(), "one", func(owned context.Context) (string, time.Time, error) {
				if owned != t.Context() {
					t.Error("retry used the cancelled context")
				}
				return "live", time.Now().Add(time.Second), nil
			})
			if err != nil {
				t.Error(err)
			}
			live <- value
		}()
		synctest.Wait()
		cancel()
		if err := <-leader; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled load = %v", err)
		}
		if got := <-live; got != "live" {
			t.Fatal("canceled caller published its result")
		}
		v, err := p.Get(t.Context(), "one", unexpected)
		if err != nil || v != "live" {
			t.Errorf("retry not retained: %q, %v", v, err)
		}
	})
}

func TestPoolReplacesIdleResultsInExpiryOrder(t *testing.T) {
	t.Parallel()
	at := time.Unix(500, 0)
	clock := func() time.Time { return at }
	pool, err := refresh.NewPool[string, string](3, clock, true)
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]int{}
	get := func(key string, until time.Time, want int) {
		t.Helper()
		value, err := pool.Get(t.Context(), key, func(context.Context) (string, time.Time, error) {
			reads[key]++
			return key, until, nil
		})
		if value != key || err != nil || reads[key] != want {
			t.Fatalf("%s: value=%q, err=%v, reads=%d; want %d", key, value, err, reads[key], want)
		}
	}
	var forever time.Time
	deadline := at.Add(time.Second)
	get("old", forever, 1)
	get("new", forever, 1)
	get("brief", deadline, 1)
	get("brief", deadline, 1)
	get("fourth", forever, 1)
	get("old", forever, 1)
	get("new", forever, 1)
	get("brief", deadline, 2)
	get("fourth", forever, 1)
	get("new", forever, 1)
	at = deadline
	get("brief", forever, 3)
	get("old", forever, 2)
	get("new", forever, 2)

	// A shorter TTL must lose even if the longer-lived key is older.
	pool.Clear()
	get("long", at.Add(time.Hour), 1)
	get("short", at.Add(time.Minute), 1)
	get("medium", at.Add(30*time.Minute), 1)
	get("newcomer", at.Add(2*time.Hour), 1)
	get("long", forever, 1)
	get("medium", forever, 1)
	get("newcomer", forever, 1)
	get("short", forever, 2)
}

func TestPoolAbandonedLoaderReleasesTheSlot(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p, err := refresh.NewPool[string, string](1, time.Now, false)
		if err != nil {
			t.Fatal(err)
		}
		gate := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _ = p.Get(t.Context(), "x", func(context.Context) (string, time.Time, error) {
				<-gate
				runtime.Goexit()
				return "", time.Time{}, nil
			})
		}()
		synctest.Wait()
		waiting := make(chan error, 1)
		go func() {
			_, err := p.Get(t.Context(), "x", unexpected)
			waiting <- err
		}()
		synctest.Wait()
		close(gate)
		<-done
		if err := <-waiting; !errors.Is(err, refresh.ErrAborted) {
			t.Fatalf("abandoned call returned %v", err)
		}
		v, err := p.Get(t.Context(), "x", func(context.Context) (string, time.Time, error) { return "recovered", time.Time{}, nil })
		if err != nil || v != "recovered" {
			t.Fatal("abandoned call blocked a later load")
		}
	})
}

func TestPoolPrefersIdleOverPendingAndLimitsKeys(t *testing.T) {
	t.Parallel()
	for _, limit := range []int{-1, 0, 65537} {
		if _, err := refresh.NewPool[string, string](limit, time.Now, true); err == nil {
			t.Errorf("accepted capacity %d", limit)
		}
	}
	if _, err := refresh.NewPool[string, string](1, nil, true); err == nil {
		t.Fatal("accepted nil clock")
	}
	bad, err := refresh.NewPool[any, string](65536, time.Now, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bad.Get(t.Context(), []byte("not comparable"), unexpected); !errors.Is(err, refresh.ErrInvalidKey) || bad.Len() != 0 {
		t.Fatalf("invalid key: %v", err)
	}
	synctest.Test(t, func(t *testing.T) {
		p, err := refresh.NewPool[string, string](2, time.Now, true)
		if err != nil {
			t.Fatal(err)
		}
		gate := make(chan struct{})
		leader := make(chan string, 1)
		go func() {
			v, err := p.Get(t.Context(), "busy", func(context.Context) (string, time.Time, error) {
				<-gate
				return "one", time.Time{}, nil
			})
			if err != nil {
				t.Error(err)
			}
			leader <- v
		}()
		synctest.Wait()
		for _, key := range []string{"idle", "fresh"} {
			if _, err := p.Get(t.Context(), key, func(context.Context) (string, time.Time, error) { return key, time.Time{}, nil }); err != nil {
				t.Fatal(err)
			}
		}
		follower := make(chan string, 1)
		go func() {
			v, err := p.Get(t.Context(), "busy", unexpected)
			if err != nil {
				t.Error(err)
			}
			follower <- v
		}()
		synctest.Wait()
		close(gate)
		if <-leader != "one" || <-follower != "one" {
			t.Fatal("busy key displaced instead of idle key")
		}
		if _, err := p.Get(t.Context(), "fresh", unexpected); err != nil {
			t.Fatal("new admission not retained")
		}
	})
}

func TestPoolEmptySlotsAndFreshDeadlines(t *testing.T) {
	t.Parallel()
	pool, err := refresh.NewPool[string, string](3, time.Now, false)
	if err != nil {
		t.Fatal(err)
	}
	reject := errors.New("source failed")
	once := func(key string, expires time.Time, requestErr error) {
		t.Helper()
		value, err := pool.Get(t.Context(), key, func(context.Context) (string, time.Time, error) {
			return key, expires, requestErr
		})
		if value != key || err != requestErr {
			t.Fatalf("%s: value=%q, err=%v", key, value, err)
		}
	}
	once("lasting", time.Time{}, nil)
	once("failed", time.Time{}, reject)
	once("expiring", time.Now().Add(time.Hour), nil)
	once("another", time.Time{}, nil)
	for _, key := range []string{"lasting", "expiring", "another"} {
		if _, err := pool.Get(t.Context(), key, unexpected); err != nil {
			t.Fatalf("evicted %s ahead of failed entry: %v", key, err)
		}
	}
	if _, err := pool.Get(t.Context(), "failed", unexpected); err == nil {
		t.Fatal("retained a failed load")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := pool.Get(ctx, "lasting", unexpected); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled caller got a value")
	}
}

func TestPoolSharesOneFreshLoadAndRefreshesAtItsDeadline(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p, err := refresh.NewPool[string, string](1, time.Now, false)
		if err != nil {
			t.Fatal(err)
		}
		gate := make(chan struct{})
		var hits int
		get := func() <-chan string {
			out := make(chan string, 1)
			go func() {
				v, err := p.Get(t.Context(), "id", func(context.Context) (string, time.Time, error) {
					hits++
					<-gate
					return "fresh", time.Now().Add(time.Second), nil
				})
				if err != nil {
					t.Error(err)
				}
				out <- v
			}()
			return out
		}
		lead := get()
		synctest.Wait()
		follow := get()
		synctest.Wait()
		close(gate)
		if <-lead != "fresh" || <-follow != "fresh" || hits != 1 {
			t.Fatal("overlapping refreshes did not reuse the fresh outcome")
		}
		time.Sleep(time.Second)
		if <-get() != "fresh" || hits != 2 {
			t.Fatal("retained at exact deadline")
		}
	})
}
