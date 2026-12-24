package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockRuntime) BeginService(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.BeginServiceFn != nil {
		return m.BeginServiceFn(ctx, ns)
	}
	return nil
}

func (m *MockRuntime) Methods(
	arrow domain.Arrow,
) []domain.MethodEntry {
	if m.MethodsFn != nil {
		return m.MethodsFn(arrow)
	}
	return nil
}

func (m *MockRuntime) ServiceRuns(
	ctx context.Context,
) ([]domain.Namespace, error) {
	if m.ServiceRunsFn != nil {
		return m.ServiceRunsFn(ctx)
	}
	return nil, nil
}

func (m *MockRuntime) StopRenewal(
	ctx context.Context,
) error {
	if m.StopRenewalFn != nil {
		return m.StopRenewalFn(ctx)
	}
	return nil
}
