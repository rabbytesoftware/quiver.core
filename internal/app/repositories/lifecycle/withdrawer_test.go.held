package lifecycle_test

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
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
<<<<<<< HEAD
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, nil, nil, openQueue(t), root, &mocks.MockOwnRow{})
=======
	lc, _ := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, openQueue(t), &mocks.MockLibrary{}, &mocks.MockRuntimeNames{}, root)
>>>>>>> 0bde1c23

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
<<<<<<< HEAD
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, nil, nil, queue, t.TempDir(), &mocks.MockOwnRow{})
=======
	lc, _ := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, queue, &mocks.MockLibrary{}, &mocks.MockRuntimeNames{}, t.TempDir())
>>>>>>> 0bde1c23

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
	lc, _ := lifecycle.New(arrow, rt, graph, queue, &mocks.MockLibrary{}, &mocks.MockRuntimeNames{}, t.TempDir())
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

func unreadableFor(
	reason error,
	living []domain.Namespace,
) *mocks.MockRuntime {
	rt := &mocks.MockRuntime{GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return nil, reason
	}}
	rt.JobRunsFn = func(context.Context, string) (found, unread []domain.Namespace, err error) { return living, nil, nil }
	return rt
}

func TestCancel_AJobWhoseRowCannotBeRead_EndsEvenWhileItInstalls(
	t *testing.T,
) {
	tests := map[string]struct {
		readErr error
		living  []domain.Namespace
		want    downloadjob.Stage
		err     error
	}{
		"nobody can read the row":   {apperrors.ErrStateUnreadable, nil, downloadjob.StageCancelled, nil},
		"the row can't be read yet": {assert.AnError, nil, downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling},
		"the row can be read":       {nil, nil, downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling},
		"a dependency still runs":   {apperrors.ErrStateUnreadable, []domain.Namespace{"a/library@v1"}, downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newLifecycle(t, &mocks.MockArrow{}, unreadableFor(tc.readErr, tc.living), &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			h.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})

			require.ErrorIs(t, h.lc.CancelJob(t.Context(), "a"), tc.err)

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, queue.Jobs[0].Stage)
			require.ErrorIs(t, h.lc.CancelJob(t.Context(), "b"), apperrors.ErrDownloadNotFound)
		})
	}
}

func TestWithdraw_AStepOfADependencyRuns_IsNamed(
	t *testing.T,
) {
	h := newLifecycle(t, &mocks.MockArrow{}, unreadableFor(nil, []domain.Namespace{"a/library@v1"}), &mocks.MockGraph{})
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
	h.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})

	for _, err := range []error{h.lc.CancelJob(t.Context(), "a"), h.lc.Withdraw(t.Context(), row)} {
		code, _, detail := apperrors.Describe(err)
		assert.Equal(t, apperrors.CodeDownloadAlreadyInstalling, code)
		assert.Equal(t, map[string]any{"namespaces": []string{"a/library@v1"}}, detail)
		assert.ErrorContains(t, err, "a/library@v1")
	}
}

func TestCancel_ADependencyThatCannotBeReadYet_KeepsTheJob(
	t *testing.T,
) {
	reads := map[domain.Namespace]error{row: apperrors.ErrStateUnreadable, "a/library@v1": assert.AnError}
	rt := unreadableFor(nil, nil)
	rt.JobRunsFn = func(context.Context, string) (living, unread []domain.Namespace, err error) {
		return nil, []domain.Namespace{row, "a/library@v1"}, nil
	}
	rt.GetRuntimeFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return nil, reads[ns]
	}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
	h.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})
	require.ErrorIs(t, h.lc.CancelJob(t.Context(), "a"), assert.AnError)
	reads["a/library@v1"] = nil

	require.NoError(t, h.lc.CancelJob(t.Context(), "a"))

	queue, err := h.queue.Queue(t.Context())
	require.NoError(t, err)
	assert.Equal(t, downloadjob.StageCancelled, queue.Jobs[0].Stage)
}

func TestCancel_AnUpdateWhoseRowCannotBeRead_PutsTheInstalledManifestBack(
	t *testing.T,
) {
	staged := []domain.Available{}
	arrow := &mocks.MockArrow{StageTargetFn: func(
		_ context.Context,
		ns domain.Namespace,
		target manifest.Fetched,
	) (*domain.Arrow, error) {
		staged = append(staged, target.Release)
		return &domain.Arrow{Namespace: ns}, nil
	}}
	arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: row, Resolved: domain.Resolved{Ref: "v1", Commit: "abc"}}, nil
	}
	h := newLifecycle(t, arrow, unreadableFor(apperrors.ErrStateUnreadable, nil), &mocks.MockGraph{})
	installed := manifest.Fetched{Release: domain.Available{Ref: "v1", Commit: "abc"}, Arrow: &domain.Arrow{Namespace: row}}
	require.NoError(t, holding.New(h.root).KeepInstalled(row, installed))
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate}))
	h.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})

	require.NoError(t, h.lc.CancelJob(t.Context(), "a"))

	assert.Equal(t, []domain.Available{installed.Release}, staged)
}

func aStepBesideAnUnreadRow(
	own error,
) *mocks.MockRuntime {
	reads := map[domain.Namespace]error{row: own, "b/other@v1": assert.AnError}
	rt := &mocks.MockRuntime{GetRuntimeFn: func(
		_ context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return nil, reads[ns]
	}}
	rt.JobRunsFn = func(
		context.Context,
		string,
	) (living, unread []domain.Namespace, err error) {
		return []domain.Namespace{"a/library@v1"}, []domain.Namespace{"b/other@v1"}, nil
	}
	return rt
}

func TestCancel_AStepRunsAndAnotherRowCannotBeRead_NamesTheStep(
	t *testing.T,
) {
	for name, own := range map[string]error{"the job's row can be read": nil, "nobody can read the job's row": apperrors.ErrStateUnreadable} {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newLifecycle(t, &mocks.MockArrow{}, aStepBesideAnUnreadRow(own), &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			h.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})

			_, _, detail := apperrors.Describe(h.lc.CancelJob(t.Context(), "a"))

			assert.Equal(t, map[string]any{"namespaces": []string{"a/library@v1"}}, detail)
		})
	}
}

type cancelMeetsBegin struct {
	reached chan struct{}
	goOn    chan struct{}
	isLost  atomic.Bool
	begun   atomic.Bool
}

func (c *cancelMeetsBegin) pass() {
	select {
	case c.reached <- struct{}{}:
		<-c.goOn
	default:
	}
}

func (c *cancelMeetsBegin) runtime(
	verb downloadjob.Verb,
) *mocks.MockRuntime {
	state := map[downloadjob.Verb]domain.ArrowState{
		downloadjob.VerbInstall: domain.ArrowStateAbsent, downloadjob.VerbUpdate: domain.ArrowStateReady,
	}[verb]
	rt := runtimeIn(&arrowState{state: state})
	rt.ListenEndedFn = func(
		context.Context,
		domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		c.pass()
		return make(chan domainRuntime.ArrowRuntime), func() {}, nil
	}
	rt.SettlePortsFn = func(
		context.Context,
		domain.Namespace,
	) error {
		c.pass()
		return nil
	}
	rt.GetRuntimeFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		if c.isLost.Load() {
			return nil, apperrors.ErrStateUnreadable
		}
		return &domainRuntime.ArrowRuntime{Ref: ns, State: state}, nil
	}
	rt.JobRunsFn = func(
		context.Context,
		string,
	) (living, unread []domain.Namespace, err error) {
		c.isLost.Store(false)
		close(c.goOn)
		synctest.Wait()
		return nil, nil, nil
	}
	begin := func(
		context.Context,
		domainRuntime.RunOrder,
	) error {
		c.begun.Store(true)
		return nil
	}
	rt.BeginInstallFn, rt.BeginUpdateFn = begin, begin
	return rt
}

func TestCancel_ABeginComesBetweenTheLookAndTheEnd_NothingStarts(
	t *testing.T,
) {
	for _, verb := range []downloadjob.Verb{downloadjob.VerbInstall, downloadjob.VerbUpdate} {
		t.Run(string(verb), cancelMeetingBegin(verb))
	}
}

func cancelMeetingBegin(
	verb downloadjob.Verb,
) func(t *testing.T) {
	return func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) { checkCancelMeetsBegin(t, verb) })
	}
}

func checkCancelMeetsBegin(
	t *testing.T,
	verb downloadjob.Verb,
) {
	c := &cancelMeetsBegin{reached: make(chan struct{}, 1), goOn: make(chan struct{})}
	h := newLifecycle(t, cataloguedArrow(), c.runtime(verb), &mocks.MockGraph{})
	h.start(t)
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{
		ID: "a", Namespace: row, Verb: verb, Target: newerTarget, Holding: holding.New(h.root).Folder(row),
	}))
	<-c.reached
	c.isLost.Store(true)

	require.NoError(t, h.lc.CancelJob(t.Context(), "a"))

	assert.Equal(t, downloadjob.StageCancelled, h.ending("a").Outcome)
	assert.False(t, c.begun.Load())
}
