package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockResumed struct {
	SettleFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ResumeRecoveryFn func(
		ctx context.Context,
	) error
	TakeNeedsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockResumed) ResumeRecovery(
	ctx context.Context,
) error {
	if m.ResumeRecoveryFn != nil {
		return m.ResumeRecoveryFn(ctx)
	}
	return nil
}

func (m *MockResumed) TakeNeeds(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.TakeNeedsFn != nil {
		return m.TakeNeedsFn(ctx, ns)
	}
	return nil
}

func (m *MockResumed) Settle(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.SettleFn != nil {
		return m.SettleFn(ctx, ns)
	}
	return nil
}
