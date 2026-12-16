package cachetest

import (
	"context"
	"errors"
	"testing"

	cache "github.com/faustbrian/go-cache/v4"
)

func TestUnavailableCheckRejectsFlattenedErrors(t *testing.T) {
	t.Parallel()

	if err := checkUnavailable(t.Context(), flatteningBackend{}); err == nil {
		t.Fatal("outage flattened into misses passed conformance")
	}
}

type flatteningBackend struct{}

func (flatteningBackend) Get(context.Context, string) (cache.Record, bool, error) {
	return cache.Record{}, false, nil
}

func (flatteningBackend) Set(context.Context, string, cache.Record, cache.Condition) (bool, error) {
	return false, nil
}

func (flatteningBackend) Delete(context.Context, string) (bool, error) {
	return false, nil
}

// Each outage call needs its own live context: a Set that only reports
// cancellation must not pass because an earlier call's context was reused.
func TestUnavailableCheckGivesEachCallALiveContext(t *testing.T) {
	t.Parallel()

	if err := checkUnavailable(t.Context(), setFlatteningBackend{}); err == nil {
		t.Fatal("Set flattening a live outage into written=false passed conformance")
	}
}

type setFlatteningBackend struct{}

func (setFlatteningBackend) Get(context.Context, string) (cache.Record, bool, error) {
	return cache.Record{}, false, errUnavailable
}

func (setFlatteningBackend) Set(ctx context.Context, _ string, _ cache.Record, _ cache.Condition) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return false, nil
}

func (setFlatteningBackend) Delete(context.Context, string) (bool, error) {
	return false, errUnavailable
}

var errUnavailable = errors.New("backend unavailable")
