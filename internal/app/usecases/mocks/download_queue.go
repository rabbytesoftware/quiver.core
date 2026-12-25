package mocks

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type MockDownloadQueue struct {
	Calls   []string
	Current downloadjob.Queue
	Err     error

	OnChangedFn  func(react func(ctx context.Context, queue downloadjob.Queue)) error
	OnProgressFn func(react func(ctx context.Context, id string, progress downloadjob.Progress)) error
	ShutdownFn   func(ctx context.Context) error
}

func (m *MockDownloadQueue) called(
	format string,
	args ...any,
) error {
	m.Calls = append(m.Calls, fmt.Sprintf(format, args...))
	return m.Err
}

func (m *MockDownloadQueue) Enqueue(
	_ context.Context,
	job downloadjob.Job,
) error {
	return m.called("enqueue %s %s", job.Verb, job.Namespace)
}

func (m *MockDownloadQueue) Advance(
	_ context.Context,
	id string,
	stage downloadjob.Stage,
) error {
	return m.called("advance %s %s", id, stage)
}

func (m *MockDownloadQueue) Replan(
	_ context.Context,
	id string,
	target domain.Available,
	_ []domain.Namespace,
) error {
	return m.called("replan %s %s", id, target.Ref)
}

func (m *MockDownloadQueue) Finish(
	_ context.Context,
	id string,
	ending downloadjob.Ending,
) error {
	return m.called("finish %s %s", id, ending.Outcome)
}

func (m *MockDownloadQueue) Pause(
	_ context.Context,
	id string,
) error {
	return m.called("pause %s", id)
}

func (m *MockDownloadQueue) Resume(
	_ context.Context,
	id string,
) error {
	return m.called("resume %s", id)
}

func (m *MockDownloadQueue) Move(
	_ context.Context,
	id string,
	position int,
) error {
	return m.called("move %s %d", id, position)
}

func (m *MockDownloadQueue) Cancel(
	_ context.Context,
	id string,
) error {
	return m.called("cancel %s", id)
}

func (m *MockDownloadQueue) ClearFinished(
	context.Context,
) error {
	return m.called("clear finished")
}

func (m *MockDownloadQueue) Report(
	_ context.Context,
	id string,
	_ downloadjob.Progress,
) {
	_ = m.called("report %s", id)
}

func (m *MockDownloadQueue) Find(
	_ context.Context,
	ns domain.Namespace,
) (downloadjob.Job, bool, error) {
	job, found := m.Current.Unfinished(ns)
	return job, found, nil
}

func (m *MockDownloadQueue) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return m.Current, m.Err
}

func (m *MockDownloadQueue) OnChanged(
	react func(ctx context.Context, queue downloadjob.Queue),
) error {
	if m.OnChangedFn != nil {
		return m.OnChangedFn(react)
	}
	return nil
}

func (m *MockDownloadQueue) OnProgress(
	react func(ctx context.Context, id string, progress downloadjob.Progress),
) error {
	if m.OnProgressFn != nil {
		return m.OnProgressFn(react)
	}
	return nil
}

func (m *MockDownloadQueue) Shutdown(
	ctx context.Context,
) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}
