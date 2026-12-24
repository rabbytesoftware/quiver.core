package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockLifecycleLateEnds struct {
	OnEndedLateFn func(
		ctx context.Context,
	)
	OnTakenAwayFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockLifecycleLateEnds) OnEndedLate(
	ctx context.Context,
) {
	if m.OnEndedLateFn != nil {
		m.OnEndedLateFn(ctx)
	}
}

func (m *MockLifecycleLateEnds) OnTakenAway(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.OnTakenAwayFn != nil {
		return m.OnTakenAwayFn(ctx, ns)
	}
	return nil
}
