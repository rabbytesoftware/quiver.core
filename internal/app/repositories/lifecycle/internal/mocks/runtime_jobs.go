package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (m *MockRuntime) JobRuns(
	ctx context.Context,
	jobID string,
) (living, unread []domain.Namespace, err error) {
	if m.JobRunsFn != nil {
		return m.JobRunsFn(ctx, jobID)
	}
	return nil, nil, nil
}

func (m *MockRuntime) OnRuntimeEnded(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	if m.OnRuntimeEndedFn != nil {
		return m.OnRuntimeEndedFn(fn)
	}
	return nil
}
