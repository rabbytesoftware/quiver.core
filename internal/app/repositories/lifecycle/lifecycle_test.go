package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	queuemocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const row = domain.Namespace("github.com/user/app@stable")

type harness struct {
	lc      lifecycle.Lifecycle
	queue   downloadqueue.DownloadQueue
	root    string
	changes chan downloadjob.Queue
	ready   func()
}

func openQueue(
	t *testing.T,
) *queuemocks.StoredQueue {
	t.Helper()
	queue, err := queuemocks.OpenQueue(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, queue.Close(context.Background())) })
	return queue
}

func newLifecycle(
	t *testing.T,
	a *mocks.MockArrow,
	rt lifecycle.Runtime,
	g *mocks.MockGraph,
) *harness {
	t.Helper()
	queue := openQueue(t)
	h := &harness{queue: queue, root: t.TempDir(), changes: make(chan downloadjob.Queue, 100), ready: queue.Ready}
	h.lc = lifecycle.New(a, rt, g, queue, h.root)
	return h
}

func (h *harness) start(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, h.lc.Start())
	h.follow(t)
	h.lc.StartJobs(context.Background())
	t.Cleanup(func() { require.NoError(t, h.lc.StopJobs(context.Background())) })
}

func (h *harness) follow(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, h.queue.OnChanged(func(
		_ context.Context,
		queue downloadjob.Queue,
	) {
		h.changes <- queue
	}))
	h.ready()
}

func (h *harness) ending(
	id string,
) *downloadjob.Ending {
	job, _ := (<-h.changes).Find(id)
	for job.Ending == nil {
		job, _ = (<-h.changes).Find(id)
	}
	return job.Ending
}

func TestContainerNew_OnRuntimeEndedError(
	t *testing.T,
) {
	expected := errors.New("subscribe error")
	rt := &mocks.MockRuntime{
		OnRuntimeEndedFn: func(func(context.Context, domainRuntime.ArrowRuntime)) error {
			return expected
		},
	}

	err := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{}).lc.Start()

	require.ErrorIs(t, err, expected)
}

const service = domain.Namespace("github.com/user/svc@v1")

func runningService(
	stopped *[]domain.Namespace,
) *mocks.MockRuntime {
	return &mocks.MockRuntime{
		ServiceRunsFn: func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{service}, nil },
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			*stopped = append(*stopped, ns)
			return nil
		},
	}
}

func TestLifecycle_Start_AnyEndStopsUnneededServices(
	t *testing.T,
) {
	var reaction func(context.Context, domainRuntime.ArrowRuntime)
	var stopped []domain.Namespace
	rt := runningService(&stopped)
	rt.OnRuntimeEndedFn = func(fn func(context.Context, domainRuntime.ArrowRuntime)) error {
		reaction = fn
		return nil
	}
	require.NoError(t, newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{}).lc.Start())
	require.NotNil(t, reaction)

	reaction(t.Context(), domainRuntime.ArrowRuntime{Ref: row})

	assert.Equal(t, []domain.Namespace{service}, stopped)
}

func TestLifecycle_WhatWasInstalledIsKeptUntilItIsUninstalled(
	t *testing.T,
) {
	reaction := func(context.Context, domainRuntime.ArrowRuntime) {}
	rt := &mocks.MockRuntime{OnRuntimeEndedFn: func(fn func(context.Context, domainRuntime.ArrowRuntime)) error {
		reaction = fn
		return nil
	}}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})
	require.NoError(t, h.lc.Start())
	kept := filepath.Join(h.root, vault.FolderName(row), "installed.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(kept), 0o750))
	require.NoError(t, os.WriteFile(kept, []byte("{}"), 0o600))
	uninstalled := func(outcome domainRuntime.ExecutionOutcome) domainRuntime.ArrowRuntime {
		return domainRuntime.ArrowRuntime{Ref: row, LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: outcome}}
	}

	require.NoError(t, h.lc.Withdraw(t.Context(), row))
	reaction(t.Context(), uninstalled(domainRuntime.ExecutionOutcomeFailed))
	assert.FileExists(t, kept)

	reaction(t.Context(), uninstalled(domainRuntime.ExecutionOutcomeSuccess))
	assert.NoFileExists(t, kept)
}

type recoveredCase struct {
	name    string
	left    domain.ArrowState
	now     domain.ArrowState
	readErr error
	isGone  bool
}

func TestLifecycle_AnArrowThatIsGoneAfterARestart_KeepsNoManifest(
	t *testing.T,
) {
	testCases := []recoveredCase{
		{name: "its uninstall was cut off", left: domain.ArrowStateAbsent, now: domain.ArrowStateAbsent, isGone: true},
		{name: "it is still installed", left: domain.ArrowStateReady, now: domain.ArrowStateReady},
		{name: "it is updated again meanwhile", left: domain.ArrowStateAbsent, now: domain.ArrowStateUpdating},
		{name: "its row can't be read", left: domain.ArrowStateAbsent, readErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			checkRecovered(t, tc)
		})
	}
}

func checkRecovered(
	t *testing.T,
	tc recoveredCase,
) {
	recovered := make(chan func(
		context.Context,
		domainRuntime.ArrowRuntime,
	), 1)
	rt := &mocks.MockRuntime{
		OnRuntimeRecoveredFn: func(
			fn func(
				context.Context,
				domainRuntime.ArrowRuntime,
			),
		) error {
			recovered <- fn
			return nil
		},
		GetStateFn: func(
			context.Context,
			domain.Namespace,
		) (domain.ArrowState, error) {
			return tc.now, tc.readErr
		},
	}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})
	require.NoError(t, h.lc.Start())
	kept := filepath.Join(h.root, vault.FolderName(row), "installed.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(kept), 0o750))
	require.NoError(t, os.WriteFile(kept, []byte("{}"), 0o600))

	(<-recovered)(t.Context(), domainRuntime.ArrowRuntime{Ref: row, State: tc.left})

	_, err := os.Stat(kept)
	assert.Equal(t, tc.isGone, os.IsNotExist(err))
}

func TestLifecycle_StopUnneededServices(
	t *testing.T,
) {
	var stopped []domain.Namespace

	newLifecycle(t, &mocks.MockArrow{}, runningService(&stopped), &mocks.MockGraph{}).lc.StopUnneededServices(t.Context())

	assert.Equal(t, []domain.Namespace{service}, stopped)
}

func TestLifecycle_AProcessThatEndedLate_StopsUnneededServicesAndWakesTheJobs(
	t *testing.T,
) {
	stopped, reads := []domain.Namespace{}, make(chan *domainRuntime.ArrowRuntime, 3)
	stillCarrying := &domainRuntime.ArrowRuntime{Ref: row, Execution: &domainRuntime.Execution{JobID: "a"}}
	reads <- stillCarrying
	rt := runningService(&stopped)
	rt.GetRuntimeFn = func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return <-reads, nil
	}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})
	h.follow(t)
	job := downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate, Stage: downloadjob.StageQueued}
	require.NoError(t, h.queue.Enqueue(t.Context(), job))
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	h.lc.StartJobs(context.Background())
	t.Cleanup(func() { require.NoError(t, h.lc.StopJobs(context.Background())) })
	reads <- stillCarrying
	reads <- &domainRuntime.ArrowRuntime{Ref: row}

	h.lc.OnEndedLate(t.Context())

	assert.Equal(t, "interrupted", h.ending("a").Code)
	assert.Equal(t, []domain.Namespace{service}, stopped)
}

func TestLifecycle_Methods(
	t *testing.T,
) {
	entries := []domain.MethodEntry{{Name: "backup"}}
	rt := &mocks.MockRuntime{MethodsFn: func(domain.Arrow) []domain.MethodEntry { return entries }}

	got, err := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{}).lc.Methods(t.Context(), domain.Arrow{Namespace: row})

	require.NoError(t, err)
	assert.Equal(t, entries, got)
}

func TestLifecycle_VerbsReachTheRuntime(
	t *testing.T,
) {
	var calls []string
	record := func(call string) { calls = append(calls, call) }
	a := &mocks.MockArrow{
		ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(context.Context, domain.Namespace, map[string]string) error {
			record("uninstall")
			return nil
		},
		BeginExecutionFn: func(_ context.Context, _ domain.Namespace, method string, _ map[string]string) error {
			record(method)
			return nil
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			record("stop")
			return nil
		},
		ForgetFn: func(context.Context, domain.Namespace) error {
			record("forget")
			return nil
		},
	}
	lc := newLifecycle(t, a, rt, &mocks.MockGraph{}).lc
	ctx := context.Background()

	require.NoError(t, lc.Uninstall(ctx, row, nil))
	require.NoError(t, lc.Execute(ctx, row, domain.MethodExecute, nil))
	require.NoError(t, lc.Stop(ctx, row))
	require.NoError(t, lc.Reset(ctx, row))

	assert.Equal(t, []string{"uninstall", domain.MethodExecute, "stop", "forget"}, calls)
}

func TestLifecycle_Execute_AnUpdateIsAJob(
	t *testing.T,
) {
	unresolved := &mocks.MockArrow{
		ResolveCataloguedFn: func(context.Context, domain.Namespace) (domain.Namespace, error) { return "", assert.AnError },
	}
	lc := newLifecycle(t, unresolved, &mocks.MockRuntime{}, &mocks.MockGraph{}).lc

	err := lc.Execute(t.Context(), row, domain.MethodUpdate, nil)

	assert.ErrorIs(t, err, assert.AnError)
}

func TestLifecycle_Recheck_AdvancesARowNothingIsInstalledFrom(
	t *testing.T,
) {
	target := domain.Available{Ref: "stable", Commit: "c2"}
	var advanced []domain.Available
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) { return &target, nil },
		AdvanceFn: func(
			_ context.Context,
			_ domain.Namespace,
			got domain.Available,
			_ *manifest.Fetched,
		) error {
			advanced = append(advanced, got)
			return nil
		},
	}

	_, err := newLifecycle(t, a, &mocks.MockRuntime{}, &mocks.MockGraph{}).lc.Recheck(context.Background(), row)

	require.NoError(t, err)
	assert.Equal(t, []domain.Available{target}, advanced)
}

func TestLifecycle_NothingSettling_HoldsNoBadgeAndDrainsAtOnce(
	t *testing.T,
) {
	lc := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}).lc

	assert.False(t, lc.Settling(row))
	assert.False(t, lc.HoldBadge(row))
	_, updating := lc.UpdateTarget(row)
	assert.False(t, updating)
	require.NoError(t, lc.Drain(context.Background()))
}

func TestLifecycle_AResetLeavesTheJobInterrupted(
	t *testing.T,
) {
	installing := make(chan struct{})
	a := &mocks.MockArrow{ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil }}
	rt := &mocks.MockRuntime{
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error {
			close(installing)
			return nil
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return make(chan domainRuntime.ArrowRuntime), func() {}, nil
		},
	}
	h := newLifecycle(t, a, rt, &mocks.MockGraph{})
	h.start(t)
	job, queued, err := h.lc.Install(t.Context(), row, nil)
	require.NoError(t, err)
	require.True(t, queued)
	<-installing

	require.NoError(t, h.lc.Reset(t.Context(), row))

	assert.Equal(t, &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "interrupted", Message: "quiver stopped while the steps ran",
	}, h.ending(job.ID))
}

func TestLifecycle_AResetThatFailsLeavesTheJobAlone(
	t *testing.T,
) {
	rt := &mocks.MockRuntime{ForgetErr: assert.AnError}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})

	assert.ErrorIs(t, h.lc.Reset(t.Context(), row), assert.AnError)
}

func TestLifecycle_LooksForAppsFirst(
	t *testing.T,
) {
	calls := []string{}
	note := func(call string) { calls = append(calls, call) }
	arrow := &mocks.MockArrow{
		CheckAvailableFn: func(
			context.Context,
			domain.Namespace,
		) (*domain.Available, error) {
			note(domain.MethodUpdate)
			return nil, nil
		},
	}
	rt := &mocks.MockRuntime{
		LookForAppsFn: func(
			context.Context,
		) {
			note("look")
		},
		GetStateFn: func(
			context.Context,
			domain.Namespace,
		) (domain.ArrowState, error) {
			return domain.ArrowStateRunning, nil
		},
		BeginUninstallFn: func(
			context.Context,
			domain.Namespace,
			map[string]string,
		) error {
			note("uninstall")
			return nil
		},
		BeginExecutionFn: func(
			_ context.Context,
			_ domain.Namespace,
			method string,
			_ map[string]string,
		) error {
			note(method)
			return nil
		},
	}
	h := newLifecycle(t, arrow, rt, &mocks.MockGraph{})

	require.NoError(t, h.lc.Execute(t.Context(), row, domain.MethodExecute, nil))
	require.NoError(t, h.lc.Execute(t.Context(), row, domain.MethodUpdate, nil))
	require.NoError(t, h.lc.Uninstall(t.Context(), row, nil))

	assert.Equal(t, []string{"look", domain.MethodExecute, "look", domain.MethodUpdate, "look", "uninstall"}, calls)
}

func TestLifecycle_Update_WaitsUntilTheRouterClosedThePorts(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		router := newSlowRouter()
		s := servingBehind(t, router)
		s.start(t)
		synctest.Wait()
		job, queued, err := s.lc.Update(t.Context(), row, nil)
		require.NoError(t, err)
		require.True(t, queued)
		synctest.Wait()

		assert.Equal(t, domain.MethodStop, s.lastMethod(t), "the router hasn't answered yet")
		close(router.answers)

		assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, s.ending(job.ID))
		assert.Equal(t, domain.MethodUpdate, s.lastMethod(t))
	})
}

func (s *server) lastMethod(
	t *testing.T,
) string {
	t.Helper()
	run, err := s.runtime.GetRuntime(t.Context(), row)
	require.NoError(t, err)
	require.NotNil(t, run.LastReturn)
	return run.LastReturn.Method
}
