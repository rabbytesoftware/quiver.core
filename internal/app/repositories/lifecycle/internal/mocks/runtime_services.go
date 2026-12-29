package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (m *MockRuntime) AwaitStopped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.AwaitStoppedFn != nil {
		return m.AwaitStoppedFn(ctx, ns)
	}
	return nil
}

func (m *MockRuntime) ReserveExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if m.ReserveExecutionFn != nil {
		return m.ReserveExecutionFn(ctx, ns, method, vars)
	}
	return nil
}

func (m *MockRuntime) SettlePorts(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.SettlePortsFn != nil {
		return m.SettlePortsFn(ctx, ns)
	}
	return nil
}

func (m *MockRuntime) BeginService(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.BeginServiceFn != nil {
		return m.BeginServiceFn(ctx, ns)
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

func (m *MockRuntime) Methods(
	arrow domain.Arrow,
) []domain.MethodEntry {
	if m.MethodsFn != nil {
		return m.MethodsFn(arrow)
	}
	return nil
}

func (m *MockRuntime) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if m.PrepareFn != nil {
		return m.PrepareFn(ctx, order)
	}
	return nil
}
