package mocks

import (
	"context"
	"slices"
	"sync"
)

type Failures struct {
	Err error

	mu      sync.Mutex
	reasons []error
}

func (f *Failures) RecordFailure(
	_ context.Context,
	_ string,
	reason error,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reasons = append(f.reasons, reason)
	return f.Err
}

func (f *Failures) Reasons() []error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reasons)
}
