package lifecycle_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (h *harness) advance(
	t *testing.T,
	stages []downloadjob.Stage,
) {
	t.Helper()
	for _, stage := range stages {
		require.NoError(t, h.queue.Advance(t.Context(), "a", stage))
	}
}

func TestWithdraw_CancelsOnlyWhatHasNotStarted(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		moves []downloadjob.Stage
		want  downloadjob.Stage
		err   error
	}{
		{"queued", nil, downloadjob.StageCancelled, nil},
		{"downloading", []downloadjob.Stage{downloadjob.StageDownloading}, downloadjob.StageCancelled, nil},
		{
			"installing",
			[]downloadjob.Stage{downloadjob.StageInstalling},
			downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			h.advance(t, tc.moves)

			require.ErrorIs(t, h.lc.Withdraw(t.Context(), row), tc.err)

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, queue.Jobs[0].Stage)
		})
	}
}

func TestWithdraw_WithoutAJob_HasNothingToDo(
	t *testing.T,
) {
	h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})

	assert.NoError(t, h.lc.Withdraw(t.Context(), row))
}

func TestWithdraw_DeletesTheFilesOfAFailedJob(
	t *testing.T,
) {
	h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
	kept := holding.New(h.root)
	job := downloadjob.Job{ID: "a", Namespace: row, Holding: kept.Folder(row)}
	require.NoError(t, kept.Claim(job))
	require.NoError(t, h.queue.Enqueue(t.Context(), job))
	require.NoError(t, h.queue.Finish(t.Context(), "a", downloadjob.Ending{Outcome: downloadjob.StageFailed}))

	require.NoError(t, h.lc.Withdraw(t.Context(), row))

	assert.NoDirExists(t, job.Holding)
}

func TestWithdraw_FilesThatCannotBeDeleted_StopNothing(
	t *testing.T,
) {
	root := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(root, nil, 0o600))
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, openQueue(t), root)

	assert.NoError(t, lc.Withdraw(t.Context(), row))
}

type unreadableQueue struct {
	jobQueue
}

func (unreadableQueue) Find(
	context.Context,
	domain.Namespace,
) (downloadjob.Job, bool, error) {
	return downloadjob.Job{}, false, assert.AnError
}

func TestWithdraw_AQueueThatCannotBeRead(
	t *testing.T,
) {
	queue := unreadableQueue{jobQueue: openQueue(t)}
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, queue, t.TempDir())

	assert.ErrorIs(t, lc.Withdraw(t.Context(), row), assert.AnError)
	assert.ErrorIs(t, lc.Uninstall(t.Context(), row, nil), assert.AnError)
}

func stoppingUnneeded(
	t *testing.T,
	queue lifecycle.Queue,
) []domain.Namespace {
	t.Helper()
	var react func(context.Context, domainRuntime.ArrowRuntime)
	var uninstalled []domain.Namespace
	rt := &mocks.MockRuntime{
		OnRuntimeEndedFn: func(fn func(context.Context, domainRuntime.ArrowRuntime)) error {
			react = fn
			return nil
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			uninstalled = append(uninstalled, ns)
			return nil
		},
	}
	graph := &mocks.MockGraph{}
	graph.ExtensionsOfFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
		return []domain.Namespace{row}, nil
	}
	arrow := &mocks.MockArrow{GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns}, nil
	}}
	lc := lifecycle.New(arrow, rt, graph, queue, t.TempDir())
	require.NoError(t, lc.Start())
	react(t.Context(), domainRuntime.ArrowRuntime{Ref: service, LastReturn: &domainRuntime.Return{Method: domain.MethodStop}})
	require.NoError(t, lc.Drain(t.Context()))
	return uninstalled
}

func TestHasJob_AnExtensionThatWaitsKeepsItsParent(
	t *testing.T,
) {
	waiting := openQueue(t)
	require.NoError(t, waiting.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
	testCases := []struct {
		name  string
		queue lifecycle.Queue
		want  []domain.Namespace
	}{
		{"no job", openQueue(t), []domain.Namespace{service}},
		{"a job that waits", waiting, nil},
		{"a queue that cannot be read", unreadableQueue{jobQueue: openQueue(t)}, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, stoppingUnneeded(t, tc.queue))
		})
	}
}
