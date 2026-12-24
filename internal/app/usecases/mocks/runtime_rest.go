package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockResting struct {
	LeftAlone  []domain.Namespace
	IsAtRestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	AwaitRestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockResting) LeaveApps(
	_ context.Context,
	names ...domain.Namespace,
) (letBack func()) {
	m.LeftAlone = names
	return func() { m.LeftAlone = nil }
}

func (m *MockResting) IsAtRest(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	if m.IsAtRestFn == nil {
		return true, nil
	}
	return m.IsAtRestFn(ctx, ns)
}

func (m *MockResting) AwaitRest(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.AwaitRestFn == nil {
		return nil
	}
	return m.AwaitRestFn(ctx, ns)
}
