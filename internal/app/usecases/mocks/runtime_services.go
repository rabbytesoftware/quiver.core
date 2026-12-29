package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockRuntime) AwaitStopped(
	_ context.Context,
	_ domain.Namespace,
) error {
	return nil
}

func (m *MockRuntime) ReserveExecution(
	_ context.Context,
	_ domain.Namespace,
	_ string,
	_ map[string]string,
) error {
	return nil
}

func (m *MockRuntime) BeginService(
	_ context.Context,
	_ domain.Namespace,
) error {
	return nil
}

func (m *MockRuntime) Methods(
	_ domain.Arrow,
) []domain.MethodEntry {
	return nil
}

func (m *MockRuntime) ServiceRuns(
	_ context.Context,
) ([]domain.Namespace, error) {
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
