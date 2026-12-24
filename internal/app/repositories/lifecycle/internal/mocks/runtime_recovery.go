package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (m *MockRuntime) JobRuns(
	ctx context.Context,
	jobID string,
) ([]domain.Namespace, error) {
	if m.JobRunsFn != nil {
		return m.JobRunsFn(ctx, jobID)
	}
	return nil, nil
}

func (m *MockRuntime) OnRuntimeRecovered(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	if m.OnRuntimeRecoveredFn != nil {
		return m.OnRuntimeRecoveredFn(fn)
	}
	return nil
}
