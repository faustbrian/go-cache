package cachetest

import (
	"encoding"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	cache "github.com/faustbrian/go-cache/v4"
	cachememory "github.com/faustbrian/go-cache/v4/adapters/memory"
)

// MemoryTTL is the fresh TTL of caches built by NewMemory.
const MemoryTTL = time.Minute

// NewMemory returns a cache over a private in-memory backend for tests. Keys
// are JSON-encoded, values use the default JSON codec, entries stay fresh for
// MemoryTTL, and the system clock is used. The cache is closed by t.Cleanup.
// Construction failures stop the test with t.Fatal. JSON encoding drops
// unexported struct fields and fields tagged json:"-", so distinct keys could
// collide; NewMemory stops the test with t.Fatal when K contains such a field.
// Build a cache with cache.New directly when a test needs a fake clock, a
// custom key encoder or other policies.
func NewMemory[K, V any](t testing.TB) *cache.Cache[K, V] {
	t.Helper()
	if field, lossy := lossyKeyField(reflect.TypeFor[K](), map[reflect.Type]bool{}); lossy {
		t.Fatalf("cachetest: key type %s: field %s is not JSON-encoded, so distinct keys could collide", reflect.TypeFor[K](), field)
	}
	backend, err := cachememory.New(cachememory.Config{
		MaxEntries: 10_000,
		MaxBytes:   64 << 20,
		Clock:      cache.SystemClock{},
	})
	if err != nil {
		t.Fatalf("cachetest: memory backend: %v", err)
	}
	keys, err := cache.NewKeySpace[K]("cachetest", "memory", 1, jsonKeyEncoder[K]{}, 256)
	if err != nil {
		t.Fatalf("cachetest: key space: %v", err)
	}
	memory, err := cache.New(cache.Config[K, V]{
		Backend: backend,
		Keys:    keys,
		TTL:     cache.TTLPolicy{TTL: MemoryTTL},
	})
	if err != nil {
		t.Fatalf("cachetest: cache: %v", err)
	}
	t.Cleanup(func() {
		if err := memory.Close(); err != nil {
			t.Errorf("cachetest: close cache: %v", err)
		}
	})
	return memory
}

var (
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

// lossyKeyField reports the first struct field, at any depth, that JSON key
// encoding omits: an unexported field or one tagged json:"-". Types with their
// own JSON or text marshaling, such as time.Time, are trusted as encoded.
func lossyKeyField(typeOf reflect.Type, seen map[reflect.Type]bool) (string, bool) {
	pointer := reflect.PointerTo(typeOf)
	if typeOf.Implements(jsonMarshaler) || typeOf.Implements(textMarshaler) ||
		pointer.Implements(jsonMarshaler) || pointer.Implements(textMarshaler) {
		return "", false
	}
	if kind := typeOf.Kind(); kind == reflect.Pointer || kind == reflect.Array || kind == reflect.Slice {
		return lossyKeyField(typeOf.Elem(), seen)
	}
	if typeOf.Kind() != reflect.Struct {
		return "", false
	}
	if seen[typeOf] {
		return "", false
	}
	seen[typeOf] = true
	for index := range typeOf.NumField() {
		field := typeOf.Field(index)
		embeddedStruct := field.Anonymous && indirect(field.Type).Kind() == reflect.Struct
		if !field.IsExported() && !embeddedStruct || field.Tag.Get("json") == "-" {
			return typeOf.String() + "." + field.Name, true
		}
		if name, lossy := lossyKeyField(field.Type, seen); lossy {
			return name, true
		}
	}
	return "", false
}

func indirect(typeOf reflect.Type) reflect.Type {
	for typeOf.Kind() == reflect.Pointer {
		typeOf = typeOf.Elem()
	}
	return typeOf
}

type jsonKeyEncoder[K any] struct{}

func (jsonKeyEncoder[K]) EncodeKey(key K) ([]byte, error) {
	return json.Marshal(key)
}
