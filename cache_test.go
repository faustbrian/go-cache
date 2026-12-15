package cache_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	cache "github.com/faustbrian/go-cache/v4"
)

func TestResultStatesAreUnambiguous(t *testing.T) {
	t.Parallel()

	if cache.Hit == cache.Miss || cache.Hit == cache.Stale || cache.Miss == cache.Stale {
		t.Fatal("hit, miss, and stale states must be distinct")
	}

	result := cache.Result[string]{State: cache.Hit, Value: ""}
	if result.State != cache.Hit || result.Value != "" {
		t.Fatalf("stored zero value must remain a hit: %#v", result)
	}
}

func TestSentinelErrorsRemainClassifiableThroughOperationError(t *testing.T) {
	t.Parallel()

	cause := errors.New("connection refused")
	err := cache.NewError(cache.BackendError, cache.OperationGet, cause)

	if !errors.Is(err, cache.ErrBackend) {
		t.Fatalf("backend error must match ErrBackend: %v", err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("backend error must preserve its cause: %v", err)
	}
	if errors.Is(err, cache.ErrMiss) {
		t.Fatalf("backend error must not match ErrMiss: %v", err)
	}
}

func TestTTLPolicyValidation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		policy cache.TTLPolicy
		valid  bool
	}{
		"absolute":       {policy: cache.TTLPolicy{TTL: time.Minute}, valid: true},
		"sliding":        {policy: cache.TTLPolicy{TTL: time.Minute, Sliding: true}, valid: true},
		"stale":          {policy: cache.TTLPolicy{TTL: time.Minute, StaleFor: time.Minute}, valid: true},
		"no ttl":         {policy: cache.TTLPolicy{}, valid: false},
		"negative ttl":   {policy: cache.TTLPolicy{TTL: -time.Second}, valid: false},
		"negative stale": {policy: cache.TTLPolicy{TTL: time.Minute, StaleFor: -time.Second}, valid: false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := test.policy.Validate()
			if test.valid && err != nil {
				t.Fatalf("expected valid policy: %v", err)
			}
			if !test.valid && !errors.Is(err, cache.ErrInvalidTTL) {
				t.Fatalf("expected ErrInvalidTTL, got %v", err)
			}
		})
	}
}

func TestNewClassifiesInvalidConfigurationAndLoadPolicy(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	valid := cache.Config[string, string]{
		Backend:  newRecordingBackend(),
		Keys:     mustStringKeySpace(t),
		Codec:    cache.JSONCodec[string]{Version: 1},
		TTL:      cache.TTLPolicy{TTL: time.Minute},
		Clock:    fixedClock{now: now},
		MaxValue: 1024,
	}

	configurationTests := map[string]struct {
		mutate  func(*cache.Config[string, string])
		message string
	}{
		"nil backend":        {func(config *cache.Config[string, string]) { config.Backend = nil }, "Backend must not be nil"},
		"typed nil backend":  {func(config *cache.Config[string, string]) { config.Backend = (*nilBackend)(nil) }, "Backend must not be nil"},
		"typed nil codec":    {func(config *cache.Config[string, string]) { config.Codec = (*nilCodec)(nil) }, "Codec must not be a typed nil"},
		"typed nil clock":    {func(config *cache.Config[string, string]) { config.Clock = (*nilClock)(nil) }, "Clock must not be a typed nil"},
		"negative value max": {func(config *cache.Config[string, string]) { config.MaxValue = -1 }, "MaxValue must not be negative"},
		"negative batch max": {func(config *cache.Config[string, string]) { config.MaxBatch = -1 }, "MaxBatch must not be negative"},
	}
	for name, test := range configurationTests {
		t.Run(name, func(t *testing.T) {
			config := valid
			test.mutate(&config)
			_, err := cache.New(config)
			if !errors.Is(err, cache.ErrInvalidConfig) {
				t.Fatalf("New returned %v, want ErrInvalidConfig", err)
			}
			if want := "invalid cache configuration: " + test.message; err.Error() != want {
				t.Fatalf("New error = %q, want %q", err, want)
			}
		})
	}

	policyTests := map[string]func(*cache.Config[string, string]){
		"negative cache TTL": func(config *cache.Config[string, string]) { config.Load.NegativeTTL = -time.Second },
		"negative loaders":   func(config *cache.Config[string, string]) { config.Load.MaxConcurrent = -1 },
		"negative waiters":   func(config *cache.Config[string, string]) { config.Load.MaxWaitersPerKey = -1 },
		"negative jitter":    func(config *cache.Config[string, string]) { config.Load.RefreshJitter = -time.Second },
	}
	for name, mutate := range policyTests {
		t.Run(name, func(t *testing.T) {
			config := valid
			mutate(&config)
			_, err := cache.New(config)
			if !errors.Is(err, cache.ErrInvalidPolicy) {
				t.Fatalf("New returned %v, want ErrInvalidPolicy", err)
			}
		})
	}
}

func TestNewDefaultsCodecClockAndValueLimit(t *testing.T) {
	t.Parallel()

	backend := newRecordingBackend()
	users, err := cache.New(cache.Config[string, string]{
		Backend: backend,
		Keys:    mustStringKeySpace(t),
		TTL:     cache.TTLPolicy{TTL: time.Minute},
	})
	if err != nil {
		t.Fatalf("New(minimal config) error = %v", err)
	}
	defer func() { _ = users.Close() }()

	before := time.Now()
	if err := users.Set(context.Background(), "ada", "Ada"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	record := backend.records[backendKey(t, "ada")]
	if string(record.Payload) != "\x01\"Ada\"" {
		t.Fatalf("payload = %q, want JSON codec version 1", record.Payload)
	}
	if record.ExpiresAt.Before(before.Add(time.Minute)) || record.ExpiresAt.After(time.Now().Add(time.Minute)) {
		t.Fatalf("ExpiresAt = %v, want system clock plus TTL", record.ExpiresAt)
	}
	result, err := users.Get(context.Background(), "ada")
	if err != nil || result.State != cache.Hit || result.Value != "Ada" {
		t.Fatalf("Get() = %+v, %v", result, err)
	}

	unbounded, err := cache.New(cache.Config[string, []byte]{
		Backend: newRecordingBackend(),
		Keys:    mustStringKeySpace(t),
		TTL:     cache.TTLPolicy{TTL: time.Minute},
		Codec:   rawCodec{},
	})
	if err != nil {
		t.Fatalf("New(raw codec) error = %v", err)
	}
	defer func() { _ = unbounded.Close() }()
	if err := unbounded.Set(context.Background(), "limit", make([]byte, 1<<20)); err != nil {
		t.Fatalf("Set(1 MiB) error = %v", err)
	}
	if err := unbounded.Set(context.Background(), "over", make([]byte, 1<<20+1)); !errors.Is(err, cache.ErrValueTooLarge) {
		t.Fatalf("Set(1 MiB + 1) error = %v, want ErrValueTooLarge", err)
	}
}

func TestNewDefaultCodecFollowsMaxValue(t *testing.T) {
	t.Parallel()

	large, err := cache.New(cache.Config[string, string]{
		Backend:  newRecordingBackend(),
		Keys:     mustStringKeySpace(t),
		TTL:      cache.TTLPolicy{TTL: time.Minute},
		MaxValue: 2 << 20,
	})
	if err != nil {
		t.Fatalf("New(MaxValue 2 MiB) error = %v", err)
	}
	defer func() { _ = large.Close() }()

	value := strings.Repeat("x", 3<<19)
	if err := large.Set(context.Background(), "large", value); err != nil {
		t.Fatalf("Set(1.5 MiB) error = %v", err)
	}
	result, err := large.Get(context.Background(), "large")
	if err != nil || result.State != cache.Hit || result.Value != value {
		t.Fatalf("Get(1.5 MiB) state = %v, length = %d, err = %v", result.State, len(result.Value), err)
	}
	if err := large.Set(context.Background(), "too-large", strings.Repeat("x", 2<<20)); !errors.Is(err, cache.ErrValueTooLarge) {
		t.Fatalf("Set(over 2 MiB) error = %v, want ErrValueTooLarge", err)
	}
}

type rawCodec struct{}

func (rawCodec) Encode(value []byte) ([]byte, error) { return value, nil }
func (rawCodec) Decode(encoded []byte) ([]byte, error) {
	return append([]byte(nil), encoded...), nil
}

func TestNewRejectsTypedNilOptionalDependencies(t *testing.T) {
	t.Parallel()

	config := cache.Config[string, string]{
		Backend: newRecordingBackend(), Keys: mustStringKeySpace(t), Codec: cache.JSONCodec[string]{Version: 1},
		TTL: cache.TTLPolicy{TTL: time.Minute}, Clock: fixedClock{now: time.Now()}, MaxValue: 1024,
		Load: cache.LoadPolicy{RefreshJitter: time.Second},
	}
	config.Jitter = (*nilJitter)(nil)
	if _, err := cache.New(config); !errors.Is(err, cache.ErrInvalidConfig) {
		t.Fatalf("typed nil jitter returned %v, want ErrInvalidConfig", err)
	}

	config.Jitter = cache.RandomJitter{}
	config.Observer = (*nilObserver)(nil)
	if _, err := cache.New(config); !errors.Is(err, cache.ErrInvalidConfig) {
		t.Fatalf("typed nil observer returned %v, want ErrInvalidConfig", err)
	}
}

func TestOperationErrorsClassifyWithoutNilUnwrapChildren(t *testing.T) {
	t.Parallel()

	tests := map[cache.ErrorKind]error{
		cache.BackendError:        cache.ErrBackend,
		cache.DecodeError:         cache.ErrDecode,
		cache.SchemaMismatchError: cache.ErrSchemaMismatch,
		cache.InvalidKeyError:     cache.ErrInvalidKey,
		cache.LimitError:          cache.ErrValueTooLarge,
		cache.PolicyError:         cache.ErrInvalidPolicy,
		cache.LoaderError:         cache.ErrLoader,
	}
	for kind, sentinel := range tests {
		err := &cache.Error{Kind: kind, Operation: cache.OperationGet}
		if !errors.Is(err, sentinel) {
			t.Fatalf("kind %d does not match %v: %v", kind, sentinel, err)
		}
		for _, child := range err.Unwrap() {
			if child == nil {
				t.Fatalf("kind %d returned nil unwrap child", kind)
			}
		}
	}
	unknown := &cache.Error{Kind: cache.ErrorKind(255), Operation: cache.OperationGet}
	if children := unknown.Unwrap(); len(children) != 0 {
		t.Fatalf("unknown cause-free kind returned children: %#v", children)
	}
}

func TestOperationErrorStringsRedactWrappedCauses(t *testing.T) {
	t.Parallel()

	var nilError *cache.Error
	if nilError.Error() != "<nil>" {
		t.Fatalf("nil error string: %q", nilError.Error())
	}
	withoutCause := &cache.Error{Operation: cache.OperationDelete}
	if withoutCause.Error() != "cache delete failed" {
		t.Fatalf("cause-free error string: %q", withoutCause.Error())
	}
	const sensitive = "redis://username:credential@cache.internal/customer"
	cause := &sensitiveCause{message: sensitive}
	withCause := cache.NewError(cache.BackendError, cache.OperationGet, cause)
	if withCause.Error() != "cache get failed: cache backend error" {
		t.Fatalf("wrapped error string: %q", withCause.Error())
	}
	if strings.Contains(withCause.Error(), sensitive) {
		t.Fatal("Error() exposed the wrapped cause")
	}
	var exposed *sensitiveCause
	if errors.As(withCause, &exposed) {
		t.Fatal("errors.As exposed the wrapped concrete cause")
	}
	if !errors.Is(withCause, cause) {
		t.Fatal("errors.Is no longer recognizes the wrapped cause")
	}
	if children := nilError.Unwrap(); children != nil {
		t.Fatalf("nil error unwrap returned %#v", children)
	}
	unknownCause := errors.New("unknown failure")
	unknown := cache.NewError(cache.ErrorKind(255), cache.OperationGet, unknownCause)
	children := unknown.Unwrap()
	if len(children) != 1 || !errors.Is(children[0], unknownCause) {
		t.Fatalf("unknown kind did not preserve cause: %#v", children)
	}
}

type sensitiveCause struct{ message string }

func (cause *sensitiveCause) Error() string { return cause.message }
