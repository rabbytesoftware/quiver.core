package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockRuntimeNames struct {
	YieldNamesFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RegainNamesFn func(
		ctx context.Context,
		ns domain.Namespace,
		from []domain.Namespace,
	) error
	SettleNamesFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockRuntimeNames) YieldNames(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.YieldNamesFn == nil {
		return nil
	}
	return m.YieldNamesFn(ctx, ns)
}

func (m *MockRuntimeNames) RegainNames(
	ctx context.Context,
	ns domain.Namespace,
	from []domain.Namespace,
) error {
	if m.RegainNamesFn == nil {
		return nil
	}
	return m.RegainNamesFn(ctx, ns, from)
}

func (m *MockRuntimeNames) SettleNames(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.SettleNamesFn == nil {
		return nil
	}
	return m.SettleNamesFn(ctx, ns)
}
