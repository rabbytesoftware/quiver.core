package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

func (m *MockRuntime) CheckExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if m.CheckExecutionFn != nil {
		return m.CheckExecutionFn(ctx, ns, method, vars)
	}
	return nil
}

func (m *MockRuntime) SettlePorts(
	_ context.Context,
	_ domain.Namespace,
) error {
	return nil
}

func (m *MockRuntime) CheckUpdate(
	_ context.Context,
	_ *domain.Arrow,
	_ map[string]string,
) error {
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
