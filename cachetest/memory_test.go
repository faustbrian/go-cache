package cachetest_test

import (
	"context"
	"errors"
	"testing"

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
