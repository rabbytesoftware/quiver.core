package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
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
