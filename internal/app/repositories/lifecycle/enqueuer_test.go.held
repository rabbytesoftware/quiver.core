package lifecycle_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const bareRow = domain.Namespace("github.com/user/app")

var (
	installedTarget = domain.Available{Ref: "stable", Commit: "c1"}
	newerTarget     = domain.Available{Ref: "stable", Commit: "c2"}
)

type arrowState struct {
	mu    sync.Mutex
	state domain.ArrowState
	last  *domainRuntime.Return
}

func (s *arrowState) set(
	state domain.ArrowState,
	last *domainRuntime.Return,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state, s.last = state, last
}

func (s *arrowState) runtime(
	ns domain.Namespace,
) *domainRuntime.ArrowRuntime {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := &domainRuntime.ArrowRuntime{Ref: ns, State: s.state, LastReturn: s.last}
	if s.last != nil && s.last.JobID != "" {
		rt.LastJobReturn = s.last
	}
	return rt
}

func cataloguedArrow() *mocks.MockArrow {
	return &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			if ns.BareNamespace() != bareRow {
				return "", apperrors.ErrNotFound
			}
			return row, nil
		},
		ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "stable", Commit: "c1"}}, nil
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) { return &newerTarget, nil },
	}
}

func runtimeIn(
	state *arrowState,
) *mocks.MockRuntime {
	return &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			return state.runtime(ns).State, nil
		},
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return state.runtime(ns), nil
		},
	}
}

type ask func(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error)

func asking(
	h *harness,
	verb downloadjob.Verb,
) ask {
	return map[downloadjob.Verb]ask{
		downloadjob.VerbInstall: h.lc.Install,
		downloadjob.VerbUpdate:  h.lc.Update,
	}[verb]
}

func TestEnqueue_AnArrowHasOneJob(
	t *testing.T,
) {
	testCases := []struct {
		verb   downloadjob.Verb
		state  domain.ArrowState
		target domain.Available
	}{
		{downloadjob.VerbInstall, domain.ArrowStateAbsent, installedTarget},
		{downloadjob.VerbUpdate, domain.ArrowStateReady, newerTarget},
	}
	for _, tc := range testCases {
		t.Run(string(tc.verb), func(t *testing.T) {
			h := newLifecycle(t, cataloguedArrow(), runtimeIn(&arrowState{state: tc.state}), &mocks.MockGraph{})
			vars := map[string]string{"PORT": "8080"}

			job, queued, err := asking(h, tc.verb)(t.Context(), bareRow, vars)
			require.NoError(t, err)
			assert.True(t, queued)
			again, queued, err := asking(h, tc.verb)(t.Context(), row, nil)
			require.NoError(t, err)
			assert.True(t, queued)

			assert.NotEmpty(t, job.ID)
			assert.False(t, job.QueuedAt.IsZero())
			assert.Equal(t, downloadjob.Job{
				ID: job.ID, Namespace: row, Verb: tc.verb, Target: tc.target, Variables: vars,
				Holding: filepath.Join(h.root, vault.FolderName(row)), Stage: downloadjob.StageQueued, QueuedAt: job.QueuedAt,
			}, job)
			assert.Equal(t, job, again)
			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, []downloadjob.Job{job}, queue.Jobs)
		})
	}
}

func TestEnqueue_NothingToDoOrRefused_LeavesNoJob(
	t *testing.T,
) {
	asIs := func(*mocks.MockArrow, *mocks.MockRuntime) {}
	testCases := []struct {
		name    string
		verb    downloadjob.Verb
		ns      domain.Namespace
		state   domain.ArrowState
		arrange func(a *mocks.MockArrow, rt *mocks.MockRuntime)
		want    error
	}{
		{name: "installed already", verb: downloadjob.VerbInstall, ns: row, state: domain.ArrowStateReady, arrange: asIs},
		{
			name: "nothing newer", verb: downloadjob.VerbUpdate, ns: row, state: domain.ArrowStateReady,
			arrange: func(a *mocks.MockArrow, _ *mocks.MockRuntime) { a.CheckAvailableFn = nil },
		},
		{
			name: "an install of an unknown arrow", verb: downloadjob.VerbInstall,
			ns: "github.com/user/other", want: apperrors.ErrNotFound, arrange: asIs,
		},
		{
			name: "an update of an unknown arrow", verb: downloadjob.VerbUpdate,
			ns: "github.com/user/other", want: apperrors.ErrNotFound, arrange: asIs,
		},
		{
			name: "an arrow removed meanwhile", verb: downloadjob.VerbInstall, ns: row, want: apperrors.ErrNotFound,
			arrange: func(a *mocks.MockArrow, _ *mocks.MockRuntime) { a.ExistsFn = nil },
		},
		{
			name: "an install that cannot run", verb: downloadjob.VerbInstall, ns: row, want: apperrors.ErrMethodNotFound,
			arrange: func(_ *mocks.MockArrow, rt *mocks.MockRuntime) {
				rt.PrepareFn = func(context.Context, domainRuntime.RunOrder) error { return apperrors.ErrMethodNotFound }
			},
		},
		{
			name: "an update of an arrow that is not installed", verb: downloadjob.VerbUpdate, ns: row,
			state: domain.ArrowStateAbsent, want: apperrors.ErrStateViolation, arrange: asIs,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a, rt := cataloguedArrow(), runtimeIn(&arrowState{state: tc.state})
			tc.arrange(a, rt)
			h := newLifecycle(t, a, rt, &mocks.MockGraph{})

			job, queued, err := asking(h, tc.verb)(t.Context(), tc.ns, nil)

			require.ErrorIs(t, err, tc.want)
			assert.False(t, queued)
			assert.Equal(t, downloadjob.Job{}, job)
			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Empty(t, queue.Jobs)
		})
	}
}

func TestEnqueue_AnotherRequestWasFaster_GivesItsJob(
	t *testing.T,
) {
	faster := downloadjob.Job{ID: "faster", Namespace: row, Stage: downloadjob.StageQueued}
	rt := runtimeIn(&arrowState{state: domain.ArrowStateAbsent})
	h := newLifecycle(t, cataloguedArrow(), rt, &mocks.MockGraph{})
	rt.PrepareFn = func(ctx context.Context, _ domainRuntime.RunOrder) error { return h.queue.Enqueue(ctx, faster) }

	job, queued, err := h.lc.Install(t.Context(), row, nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, faster, job)
}

func TestEnqueue_AskedAgainUntilTheJobIsRecorded_GivesTheSameJob(
	t *testing.T,
) {
	state := &arrowState{state: domain.ArrowStateAbsent}
	began, ended := make(chan domainRuntime.RunOrder, 1), make(chan domainRuntime.ArrowRuntime, 1)
	rt := runtimeIn(state)
	rt.BeginInstallFn = func(_ context.Context, order domainRuntime.RunOrder) error {
		state.set(domain.ArrowStateInstalling, nil)
		began <- order
		return nil
	}
	rt.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return ended, func() {}, nil
	}
	h := newLifecycle(t, cataloguedArrow(), rt, &mocks.MockGraph{})
	h.start(t)
	first, _, err := h.lc.Install(t.Context(), row, nil)
	require.NoError(t, err)
	order := <-began
	assert.Equal(t, domainRuntime.RunOrder{
		Namespace: row, Method: domain.MethodInstall, JobID: first.ID, Holding: first.Holding,
	}, order)
	state.set(domain.ArrowStateReady, &domainRuntime.Return{JobID: first.ID, Outcome: domainRuntime.ExecutionOutcomeSuccess})
	again, queued, err := h.lc.Install(t.Context(), row, nil)
	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, first.ID, again.ID)
	require.ErrorIs(t, h.lc.Uninstall(t.Context(), row, nil), apperrors.ErrDownloadAlreadyInstalling)

	ended <- *state.runtime(row)
	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, h.ending(first.ID))
	_, queued, err = h.lc.Install(t.Context(), row, nil)

	require.NoError(t, err)
	assert.False(t, queued, "the job is recorded as done and the arrow is installed")
}

type jobQueue = lifecycle.Queue

type brokenQueue struct {
	jobQueue
}

func (brokenQueue) Enqueue(
	context.Context,
	downloadjob.Job,
) error {
	return assert.AnError
}

func (brokenQueue) OnChanged(
	func(ctx context.Context, queue downloadjob.Queue),
) error {
	return assert.AnError
}

func TestEnqueue_AQueueThatCannotBeWritten(
	t *testing.T,
) {
	rt := runtimeIn(&arrowState{state: domain.ArrowStateAbsent})
<<<<<<< HEAD
	lc := lifecycle.New(cataloguedArrow(), rt, &mocks.MockGraph{}, nil, nil, brokenQueue{jobQueue: openQueue(t)}, t.TempDir(), &mocks.MockOwnRow{})
=======
	lc, _ := lifecycle.New(cataloguedArrow(), rt, &mocks.MockGraph{}, brokenQueue{jobQueue: openQueue(t)}, &mocks.MockLibrary{}, &mocks.MockRuntimeNames{}, t.TempDir())
>>>>>>> 0bde1c23

	job, queued, err := lc.Install(t.Context(), row, nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, queued)
	assert.Equal(t, downloadjob.Job{}, job)
	require.ErrorIs(t, lc.Start(), assert.AnError)
}

<<<<<<< HEAD
func verbsOf(
	jobs []downloadjob.Job,
) []downloadjob.Verb {
	verbs := make([]downloadjob.Verb, 0, len(jobs))
	for _, job := range jobs {
		verbs = append(verbs, job.Verb)
	}
	return verbs
}

func TestExecute_AnInstallIsTheOrdinaryOne(
	t *testing.T,
) {
	tests := map[domain.ArrowState][]downloadjob.Verb{
		domain.ArrowStateReady:  {},
		domain.ArrowStateAbsent: {downloadjob.VerbInstall},
	}
	for state, want := range tests {
		t.Run(string(state), func(t *testing.T) {
			h := newLifecycle(t, cataloguedArrow(), runtimeIn(&arrowState{state: state}), &mocks.MockGraph{})

			require.NoError(t, h.lc.Execute(t.Context(), row, domain.MethodInstall, nil))

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, want, verbsOf(queue.Jobs))
		})
	}
}

func dependingOn(
	dependents ...domain.Namespace,
) *mocks.MockGraph {
	return &mocks.MockGraph{GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
		return dependents, nil
	}}
}

func notingUninstalls(
	began *[]domain.Namespace,
) func(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	return func(
		_ context.Context,
		ns domain.Namespace,
		_ map[string]string,
	) error {
		*began = append(*began, ns)
		return nil
	}
}

func TestLifecycle_Execute_AnUninstallAsksWhoNeedsTheArrow(
	t *testing.T,
) {
	tests := map[string]struct {
		graph *mocks.MockGraph
		want  error
		began []domain.Namespace
	}{
		"needed":     {dependingOn("github.com/user/site@v1"), apperrors.ErrDependentsExist, nil},
		"not needed": {dependingOn(), nil, []domain.Namespace{row}},
	}
	for name, tt := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			var began []domain.Namespace
			rt := runtimeIn(&arrowState{state: domain.ArrowStateReady})
			rt.BeginUninstallFn = notingUninstalls(&began)
			lc := newLifecycle(t, cataloguedArrow(), rt, tt.graph).lc

			err := lc.Execute(t.Context(), bareRow, domain.MethodUninstall, nil)

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.began, began)
			assert.Equal(t, lc.Uninstall(t.Context(), bareRow, nil), err)
		})
	}
=======
func TestInstall_IsMarkedAsWantedBeforeItIsQueued(
	t *testing.T,
) {
	arrow := cataloguedArrow()
	h := newLifecycle(t, arrow, runtimeIn(&arrowState{state: domain.ArrowStateAbsent}), &mocks.MockGraph{})
	arrow.MarkUserInstalledFn = func(context.Context, domain.Namespace) error { return assert.AnError }

	_, queued, err := h.lc.Install(t.Context(), row, nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, queued)
	_, found, err := h.queue.Find(t.Context(), row)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestInstall_AClientThatLeavesAfterThePlanLeavesTheJob(
	t *testing.T,
) {
	arrow := cataloguedArrow()
	h := newLifecycle(t, arrow, runtimeIn(&arrowState{state: domain.ArrowStateAbsent}), &mocks.MockGraph{})
	client, leave := context.WithCancel(t.Context())
	arrow.MarkUserInstalledFn = func(ctx context.Context, _ domain.Namespace) error {
		leave()
		return ctx.Err()
	}

	job, queued, err := h.lc.Install(client, row, nil)

	require.NoError(t, err)
	assert.True(t, queued)
	found, _, err := h.queue.Find(t.Context(), row)
	require.NoError(t, err)
	assert.Equal(t, job, found)
}

func TestInstall_AClientThatLeavesWhileAJobIsOpenIsMarkedAllTheSame(
	t *testing.T,
) {
	arrow, marked := cataloguedArrow(), make(chan error, 2)
	h := newLifecycle(t, arrow, runtimeIn(&arrowState{state: domain.ArrowStateAbsent}), &mocks.MockGraph{})
	arrow.MarkUserInstalledFn = func(
		ctx context.Context,
		_ domain.Namespace,
	) error {
		marked <- ctx.Err()
		return nil
	}
	_, _, err := h.lc.Install(t.Context(), row, nil)
	require.NoError(t, err)
	client, leave := context.WithCancel(t.Context())
	arrow.ExistsFn = func(
		context.Context,
		domain.Namespace,
	) (bool, error) {
		leave()
		return true, nil
	}

	_, queued, err := h.lc.Install(client, row, nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, []error{nil, nil}, []error{<-marked, <-marked})
>>>>>>> 0bde1c23
}
