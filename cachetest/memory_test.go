package cachetest_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	cache "github.com/faustbrian/go-cache/v4"
	"github.com/faustbrian/go-cache/v4/cachetest"
)

type accountKey struct {
	Tenant string
	ID     int
}

func TestNewMemoryStoresAndRemembersTypedValues(t *testing.T) {
	t.Parallel()

	users := cachetest.NewMemory[accountKey, string](t)
	ctx := context.Background()
	key := accountKey{Tenant: "acme", ID: 42}

	calls := 0
	load := func(context.Context, accountKey) (string, error) {
		calls++
		return "Ada", nil
	}
	for range 2 {
		value, err := users.Remember(ctx, key, load)
		if err != nil || value != "Ada" {
			t.Fatalf("Remember() = %q, %v", value, err)
		}
	}
	if calls != 1 {
		t.Fatalf("loader calls = %d, want 1", calls)
	}
	result, err := users.Get(ctx, accountKey{Tenant: "other", ID: 42})
	if err != nil || result.State != cache.Miss {
		t.Fatalf("Get(other tenant) = %+v, %v; keys must include every field", result, err)
	}
}

func TestNewMemoryClosesOnCleanup(t *testing.T) {
	t.Parallel()

	var closed *cache.Cache[string, int]
	t.Run("owner", func(t *testing.T) {
		closed = cachetest.NewMemory[string, int](t)
	})
	_, err := closed.Remember(context.Background(), "k", func(context.Context, string) (int, error) { return 1, nil })
	if !errors.Is(err, cache.ErrClosed) {
		t.Fatalf("Remember after cleanup error = %v, want ErrClosed", err)
	}
}

type fatalRecorder struct {
	testing.TB
	message string
}

func (recorder *fatalRecorder) Helper() {}

func (recorder *fatalRecorder) Fatalf(format string, args ...any) {
	recorder.message = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func newMemoryFatal[K any](t *testing.T) string {
	t.Helper()
	recorder := &fatalRecorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		cachetest.NewMemory[K, string](recorder)
	}()
	<-done
	return recorder.message
}

type unexportedKey struct {
	Tenant string
	id     int
}

type ignoredKey struct {
	Tenant string
	ID     int `json:"-"`
}

type nestedKey struct {
	Region string
	Inner  []unexportedKey
}

type embeddedBase struct{ ID int }

type embeddedKey struct {
	embeddedBase
	Tenant string
}

type timedKey struct {
	At time.Time
	ID int
}

func TestNewMemoryRejectsKeysWithFieldsJSONDrops(t *testing.T) {
	t.Parallel()

	// Two such keys differ only in a field JSON drops.
	if a, b := (unexportedKey{Tenant: "a", id: 1}), (unexportedKey{Tenant: "a", id: 2}); a == b {
		t.Fatal("fixture keys must differ")
	}
	for name, message := range map[string]string{
		"unexported": newMemoryFatal[unexportedKey](t),
		"json dash":  newMemoryFatal[ignoredKey](t),
		"nested":     newMemoryFatal[*nestedKey](t),
	} {
		if !strings.Contains(message, "could collide") {
			t.Errorf("%s key: fatal message = %q, want a collision diagnostic", name, message)
		}
	}
	if message := newMemoryFatal[ignoredKey](t); !strings.Contains(message, "ignoredKey.ID") {
		t.Errorf("fatal message = %q, want the field name", message)
	}
	for name, message := range map[string]string{
		"embedded exported fields": newMemoryFatal[embeddedKey](t),
		"marshaler field":          newMemoryFatal[timedKey](t),
		"scalar":                   newMemoryFatal[int](t),
	} {
		if message != "" {
			t.Errorf("%s key: unexpected fatal %q", name, message)
		}
	}
}
