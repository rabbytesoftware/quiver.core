package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockDownloadQueue) AwaitClosing(
	context.Context,
	string,
	domain.Namespace,
) error {
	return m.called("await closing")
}

func (m *MockDownloadQueue) EndWait(
	context.Context,
	string,
) error {
	return m.called("end wait")
}
