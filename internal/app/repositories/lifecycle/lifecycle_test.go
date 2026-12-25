package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	queuemocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	enginemocks "github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const row = domain.Namespace("github.com/user/app@stable")

type harness struct {
	own     *mocks.MockOwnRow
	lc      lifecycle.Lifecycle
	queue   *unendingQueue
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
	stored := openQueue(t)
	queue := &unendingQueue{DownloadQueue: stored, refused: make(chan struct{}, 1)}
	h := &harness{own: &mocks.MockOwnRow{}, queue: queue, root: t.TempDir(), changes: make(chan downloadjob.Queue, 100), ready: stored.Ready}
	h.lc = lifecycle.New(a, rt, g, &enginemocks.Vault{}, &enginemocks.Netbridge{}, queue, h.root, h.own)
	return h
}

func (h *harness) start(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, h.lc.Start())
	h.follow(t)
	h.lc.StartJobs(context.Background(), "quiver/core", "c1")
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

func TestLifecycle_ADependencyWhoseUninstallWasCutOff_TakesItsNeedsWithIt(
	t *testing.T,
) {
	needed := domain.Namespace("github.com/user/needed@v1")
	var uninstalled []domain.Namespace
	rt := &mocks.MockRuntime{
		GetStateFn: func(
			context.Context,
			domain.Namespace,
		) (domain.ArrowState, error) {
			return domain.ArrowStateReady, nil
		},
		BeginUninstallFn: func(
			_ context.Context,
			ns domain.Namespace,
			_ map[string]string,
		) error {
			uninstalled = append(uninstalled, ns)
			return nil
		},
	}
	arrow := &mocks.MockArrow{GetFn: func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{}, nil
	}}
	graph := &mocks.MockGraph{ResolveFn: func(
		context.Context,
		domain.Namespace,
	) (models.Plan, error) {
		return models.Plan{{Namespace: needed, Type: domain.ToolDep}}, nil
	}}
	h := newLifecycle(t, arrow, rt, graph)
	kept := filepath.Join(h.root, vault.FolderName(row), "installed.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(kept), 0o750))
	require.NoError(t, os.WriteFile(kept, []byte("{}"), 0o600))

	require.NoError(t, h.lc.OnTakenAway(t.Context(), row))

	assert.NoFileExists(t, kept)
	assert.Equal(t, []domain.Namespace{needed}, uninstalled)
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
	var stopped []domain.Namespace
	var current atomic.Pointer[domainRuntime.ArrowRuntime]
	current.Store(&domainRuntime.ArrowRuntime{Ref: row, Execution: &domainRuntime.Execution{JobID: "a"}})
	rt := runningService(&stopped)
	rt.GetRuntimeFn = func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return current.Load(), nil
	}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})
	h.follow(t)
	job := downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate, Stage: downloadjob.StageQueued}
	require.NoError(t, h.queue.Enqueue(t.Context(), job))
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	h.lc.StartJobs(context.Background(), "quiver/core", "c1")
	t.Cleanup(func() { require.NoError(t, h.lc.StopJobs(context.Background())) })
	current.Store(&domainRuntime.ArrowRuntime{Ref: row})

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
	require.NoError(t, lc.Execute(ctx, row, domain.MethodStop, nil))
	require.NoError(t, lc.Reset(ctx, row))

	assert.Equal(t, []string{"uninstall", domain.MethodExecute, "stop", "stop", "forget"}, calls)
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
		GetStateFn: func(
			context.Context,
			domain.Namespace,
		) (domain.ArrowState, error) {
			return domain.ArrowStateReady, nil
		},
		LookForAppsFn: func(
			context.Context,
		) {
			note("look")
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

func TestLifecycle_CoreLeavesAfterItsOwnUpdateRan_TheNextStartSaysHowItWentOnceItAnswered(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		s := updatedCore(t)
		assert.Equal(t, downloadjob.StageInstalling, s.lastStage(t))

		require.NoError(t, s.lc.StopJobs(t.Context()))
		require.NoError(t, s.lc.Drain(t.Context()))
		assert.Equal(t, downloadjob.StageInstalling, s.lastStage(t))

		next := lifecycle.New(s.catalog, s.runtime, &mocks.MockGraph{}, &enginemocks.Vault{}, &enginemocks.Netbridge{}, s.queue, s.root, s.own)
		next.StartJobs(context.Background(), row.BareNamespace(), "c1")
		synctest.Wait()
		assert.Equal(t, downloadjob.StageInstalling, s.lastStage(t), "what started can still be taken back")
		next.Answered()
		synctest.Wait()
		assert.Equal(t, downloadjob.StageFailed, s.lastStage(t), "the row has another commit")
		require.NoError(t, next.StopJobs(t.Context()))
	})
}

func TestLifecycle_NothingTakesOverFromCore_ItsUpdateFails(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		s := updatedCore(t)

		time.Sleep(2 * time.Minute)
		synctest.Wait()

		assert.Equal(t, downloadjob.StageFailed, s.lastStage(t))
		require.NoError(t, s.lc.StopJobs(t.Context()))
	})
}

func TestLifecycle_TheEndOfCoresUpdateWasNeverWritten_TheBuildThatRunsDecides(
	t *testing.T,
) {
	for commit, want := range map[string]downloadjob.Stage{
		"c1": downloadjob.StageFailed, "c2": downloadjob.StageDone, "": downloadjob.StageInstalling,
	} {
		t.Run("runs "+commit, func(
			t *testing.T,
		) {
			checkWithoutAnEnd(t, commit, want)
		})
	}
}

func checkWithoutAnEnd(
	t *testing.T,
	commit string,
	want downloadjob.Stage,
) {
	t.Helper()
	synctest.Test(t, func(
		t *testing.T,
	) {
		assert.Equal(t, want, stageWithoutAnEnd(t, commit))
	})
}

func stageWithoutAnEnd(
	t *testing.T,
	commit string,
) downloadjob.Stage {
	t.Helper()
	rt := &mocks.MockRuntime{GetRuntimeFn: func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{Ref: row, State: domain.ArrowStateReady}, nil
	}}
	a := &mocks.MockArrow{GetFn: func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: row, Resolved: domain.Resolved{Commit: commit}}, nil
	}}
	h := newLifecycle(t, a, rt, &mocks.MockGraph{})
	left := downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate, Target: domain.Available{Ref: "v2", Commit: "c2"}}
	require.NoError(t, h.queue.Enqueue(t.Context(), left))
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	h.lc.StartJobs(context.Background(), row.BareNamespace(), commit)
	h.lc.Answered()
	synctest.Wait()
	require.NoError(t, h.lc.StopJobs(t.Context()))
	return h.lastStage(t)
}

func TestLifecycle_ABuildThatDoesNotKnowItself_LeavesTheJobUntilItsRowIsReset(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		s := updatedCore(t)
		require.NoError(t, s.lc.StopJobs(t.Context()))
		next := lifecycle.New(s.catalog, s.runtime, &mocks.MockGraph{}, &enginemocks.Vault{}, &enginemocks.Netbridge{}, s.queue, s.root, s.own)
		next.StartJobs(context.Background(), row.BareNamespace(), "")
		next.Answered()
		synctest.Wait()
		assert.Equal(t, downloadjob.StageInstalling, s.lastStage(t))

		require.NoError(t, next.Reset(t.Context(), row))
		synctest.Wait()

		assert.Equal(t, downloadjob.StageFailed, s.lastStage(t))
		require.NoError(t, next.StopJobs(t.Context()))
	})
}

func updatedCore(
	t *testing.T,
) *server {
	t.Helper()
	router := newSlowRouter()
	close(router.answers)
	s := servingBehind(t, router)
	require.NoError(t, s.lc.Start())
	s.follow(t)
	s.lc.StartJobs(context.Background(), row.BareNamespace(), "c1")
	_, _, err := s.lc.Update(t.Context(), row, nil)
	require.NoError(t, err)
	synctest.Wait()
	assert.Equal(t, domain.MethodUpdate, s.lastMethod(t))
	return s
}

func (h *harness) lastStage(
	t *testing.T,
) downloadjob.Stage {
	t.Helper()
	queue, err := h.queue.Queue(t.Context())
	require.NoError(t, err)
	return queue.Jobs[len(queue.Jobs)-1].Stage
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

func (s *switching) verbs(
	ctx context.Context,
	ns domain.Namespace,
) map[string]error {
	_, _, install := s.lc.Install(ctx, ns, nil)
	_, _, update := s.lc.Update(ctx, ns, nil)
	_, recheck := s.lc.Recheck(ctx, ns)
	_, add := s.lc.EnterName("add", ns)
	return map[string]error{
		"install":             install,
		"update":              update,
		"recheck":             recheck,
		"add":                 add,
		"uninstall":           s.lc.Uninstall(ctx, ns, nil),
		"execute":             s.lc.Execute(ctx, ns, domain.MethodExecute, nil),
		"a method of its own": s.lc.Execute(ctx, ns, "backup", nil),
		"_install":            s.lc.Execute(ctx, ns, domain.MethodInstall, nil),
		"_update":             s.lc.Execute(ctx, ns, domain.MethodUpdate, nil),
		"_uninstall":          s.lc.Execute(ctx, ns, domain.MethodUninstall, nil),
		"remove":              s.lc.Remove(ctx, ns),
		"stop":                s.lc.Stop(ctx, ns),
		"reset":               s.lc.Reset(ctx, ns),
	}
}

func TestSwitch_WhileItRuns_BothNamesAreHeld(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	order := <-s.began
	s.arrow.ResolveCataloguedFn = nil

	for _, ns := range job.Names() {
		for verb, err := range s.verbs(t.Context(), ns) {
			assert.ErrorIs(t, err, apperrors.ErrStateViolation, "%s %s", verb, ns)
		}
	}

	assert.Equal(t, job.ID, order.JobID)
	assert.True(t, s.lc.Settling(row))
	assert.True(t, s.lc.HoldBadge(switchedRow))
	s.end(job.ID, domainRuntime.ExecutionOutcomeSuccess)
	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, s.ending(job.ID))
	assert.False(t, s.lc.Settling(row))
	assert.False(t, s.lc.HoldBadge(switchedRow))
	assert.Equal(t, []domain.Namespace{switchedRow}, s.runtime.Inherited)
	assert.Equal(t, []domain.Namespace{switchedRow}, s.arrow.Retargeted)
}

func TestSwitch_WhileADependencyInstalls_AResetIsRefused(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	added := domain.Namespace("github.com/user/tool@v1")
	s.graph.DiffDepsFn = func(*domain.Arrow, *domain.Arrow) models.DepDiff {
		return models.DepDiff{Added: []domain.Namespace{added}}
	}
	s.graph.DeclaredFn = func(*domain.Arrow) []domain.Namespace { return []domain.Namespace{added} }
	s.runtime.GetStateFn = func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
		if ns == added {
			return domain.ArrowStateAbsent, nil
		}
		return domain.ArrowStateReady, nil
	}
	installs := make(chan domainRuntime.RunOrder, 1)
	s.runtime.BeginInstallFn = func(_ context.Context, order domainRuntime.RunOrder) error {
		installs <- order
		return nil
	}
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	require.Equal(t, added, (<-installs).Namespace)

	for _, ns := range []domain.Namespace{row, bareRow.WithRef("STABLE"), switchedRow} {
		assert.ErrorIs(t, s.lc.Reset(t.Context(), ns), apperrors.ErrStateViolation, ns)
	}

	s.ended <- domainRuntime.ArrowRuntime{Ref: added, State: domain.ArrowStateAbsent, LastReturn: &domainRuntime.Return{
		Method: domain.MethodInstall, JobID: job.ID, Outcome: domainRuntime.ExecutionOutcomeFailed,
	}}
	assert.Equal(t, "dependency_failed", s.ending(job.ID).Code)
}

func TestSwitch_WhileItsAppIsOpen_OnlyUsingItIsFree(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	waits, closed := make(chan struct{}), make(chan struct{})
	isClosed := atomic.Bool{}
	s.runtime.IsAtRestFn = func(context.Context, domain.Namespace) (bool, error) { return isClosed.Load(), nil }
	s.runtime.AwaitRestFn = func(context.Context, domain.Namespace) error {
		close(waits)
		<-closed
		return nil
	}
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	<-s.began
	s.end(job.ID, domainRuntime.ExecutionOutcomeSuccess)
	<-waits
	free := map[string]bool{"execute": true, "a method of its own": true, "stop": true}

	verbs := s.verbs(t.Context(), row)
	for verb, err := range verbs {
		assert.Equal(t, !free[verb], errors.Is(err, apperrors.ErrStateViolation), "%s: %v", verb, err)
	}
	require.EqualError(t, verbs["reset"], "cannot reset: arrow is waiting for its app to be closed, to switch to another version")
	_, err = s.lc.EnterName("add", switchedRow)
	require.EqualError(t, err, "cannot add: arrow is waiting for its app to be closed, to switch to another version")
	_, err = s.lc.EnterNeeds("add", &domain.Arrow{})
	require.NoError(t, err)
	s.graph.DeclaredFn = func(*domain.Arrow) []domain.Namespace { return []domain.Namespace{row} }
	_, err = s.lc.EnterNeeds("add", &domain.Arrow{})
	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	s.graph.DeclaredFn = nil

	isClosed.Store(true)
	close(closed)

	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, s.ending(job.ID))
}
