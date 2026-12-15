package cache_test

import (
	"context"
	"fmt"
	"time"

	cache "github.com/faustbrian/go-cache/v4"
	cachememory "github.com/faustbrian/go-cache/v4/adapters/memory"
)

func ExampleCache_GetOrLoad() {
	backend, _ := cachememory.New(cachememory.Config{
		MaxEntries: 100,
		MaxBytes:   1 << 20,
		Clock:      cache.SystemClock{},
	})
	keys, _ := cache.NewKeySpace("example", "greeting", 1, cache.StringKeyEncoder{}, 128)
	store, _ := cache.New(cache.Config[string, string]{
		Backend: backend,
		Keys:    keys,
		TTL:     cache.TTLPolicy{TTL: time.Minute},
	})
	defer func() { _ = store.Close() }()

	result, err := store.GetOrLoad(context.Background(), "hello",
		func(context.Context, string) (cache.LoadResult[string], error) {
			return cache.LoadResult[string]{Value: "world", Found: true}, nil
		})
	fmt.Println(result.State == cache.Hit, result.Value, err)
	// Output: true world <nil>
}

func ExampleCache_Remember() {
	backend, _ := cachememory.New(cachememory.Config{
		MaxEntries: 100,
		MaxBytes:   1 << 20,
		Clock:      cache.SystemClock{},
	})
	keys, _ := cache.NewKeySpace("example", "squares", 1, cache.StringKeyEncoder{}, 128)
	store, _ := cache.New(cache.Config[string, int]{
		Backend: backend,
		Keys:    keys,
		TTL:     cache.TTLPolicy{TTL: time.Minute},
	})
	defer func() { _ = store.Close() }()

	loads := 0
	square := func(context.Context, string) (int, error) {
		loads++
		return 49, nil
	}
	first, _ := store.Remember(context.Background(), "7", square)
	second, _ := store.Remember(context.Background(), "7", square)
	fmt.Println(first, second, loads)
	// Output: 49 49 1
}
