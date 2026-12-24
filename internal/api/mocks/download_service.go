package mocks

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type DownloadService struct {
	Current downloadjob.Queue
	Calls   []string
	Err     error
}

func (m *DownloadService) called(
	format string,
	args ...any,
) error {
	m.Calls = append(m.Calls, fmt.Sprintf(format, args...))
	return m.Err
}

func (m *DownloadService) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return m.Current, m.Err
}

func (m *DownloadService) Pause(
	_ context.Context,
	id string,
) error {
	return m.called("pause %s", id)
}

func (m *DownloadService) Resume(
	_ context.Context,
	id string,
) error {
	return m.called("resume %s", id)
}

func (m *DownloadService) Move(
	_ context.Context,
	id string,
	position int,
) error {
	return m.called("move %s %d", id, position)
}

func (m *DownloadService) Cancel(
	_ context.Context,
	id string,
) error {
	return m.called("cancel %s", id)
}

func (m *DownloadService) ClearFinished(
	context.Context,
) error {
	return m.called("clear finished")
}

func (m *DownloadService) Answered() {
	_ = m.called("answered")
}
