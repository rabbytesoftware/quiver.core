package runtimeinternal_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type mockCatalog struct {
	listResult []models.ArrowView
	listErr    error
}

func (m *mockCatalog) listFn() func(ctx context.Context) ([]models.ArrowView, error) {
	return func(ctx context.Context) ([]models.ArrowView, error) {
		return m.listResult, m.listErr
	}
}

func newTestAsynxRuntime(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func seedRunningRuntime(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	pid int,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.BeginExecution{
		Namespace: ns,
		Method:    domain.MethodExecute,
	})
	require.NoError(t, err)

	if pid > 0 {
		_, err = ax.Send(context.Background(), commands.RecordPID{
			Namespace: ns,
			Process:   domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: pid}}},
		})
		require.NoError(t, err)
	}
}

func seedInstallingRuntime(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
}

func makeArrowView(
	ns domain.Namespace,
) models.ArrowView {
	return models.ArrowView{
		Namespace: ns.BareNamespace(),
		Metadata:  domain.Arrow{Namespace: ns},
		Versions: []models.VersionView{
			{Namespace: ns, State: domain.ArrowStateAbsent},
		},
	}
}

func TestRecoverTransients_ListError_ReturnsEarly(
	t *testing.T,
) {
	cat := &mockCatalog{listErr: assert.AnError}
	axRuntime := newTestAsynxRuntime(t)
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
}

func TestRecoverTransients_NoItems_Noop(
	t *testing.T,
) {
	cat := &mockCatalog{listResult: nil}
	axRuntime := newTestAsynxRuntime(t)
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
}

func TestRecoverTransients_StableState_Nothing(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)

	_, err := axRuntime.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = axRuntime.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_InstallingState_RecoverInterrupted(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedInstallingRuntime(t, axRuntime, ns)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)

	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
}

func TestRecoverTransients_RunningWithLivePID_Detach(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{
		IsTakenFn: func(pid int) bool { return true },
	}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateDetached, got.State)
}

func TestRecoverTransients_RunningWithDeadPID_RecoverInterrupted(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{
		IsTakenFn: func(pid int) bool { return false },
	}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_RunningWithNoPID_RecoverInterrupted(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 0)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_PreloadError_SkipsItem(
	t *testing.T,
) {
	ns := testNs()

	axRuntime := newTestAsynxRuntime(t)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
}

func TestRecoverTransients_RuntimeGetError_SkipsItem(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
}

func TestRecoverTransients_AsynxGetNotFound_SkipsItem(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)

	_, err := axRuntime.Get(context.Background(), ns.String())
	assert.True(t, isNotFoundErr(err))
}

func TestRecoverTransients_LivePID_Detaches(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/otherarrow@v1.0.0")
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 66666)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{
		IsTakenFn: func(pid int) bool { return true },
	}

	recoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateDetached, got.State)
	assert.Nil(t, got.Execution)
}

func isNotFoundErr(
	err error,
) bool {
	return err != nil && (err == asynxModels.ErrNotFound ||
		err.Error() == "asynx: aggregate not found")
}

func TestRecoverTransients_OrphanNotInCatalog_Recovers(
	t *testing.T,
) {
	orphan := domain.Namespace("github.com/u/orphan@main")

	axRuntime := newTestAsynxRuntime(t)
	seedInstallingRuntime(t, axRuntime, orphan)

	listArrows := func(context.Context) ([]models.ArrowView, error) {
		return nil, nil
	}
	listAgg := func(context.Context) ([]domain.Namespace, error) {
		return []domain.Namespace{orphan}, nil
	}

	w := &mocks.Wizard{}
	recoverTransients(context.Background(), listArrows, listAgg, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), orphan.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State,
		"orphan stuck in installing should be recovered to absent")
}

func TestRecoverTransients_UnionDeduplicates(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/u/dup@v1")

	axRuntime := newTestAsynxRuntime(t)
	seedInstallingRuntime(t, axRuntime, ns)

	listArrows := func(context.Context) ([]models.ArrowView, error) {
		return []models.ArrowView{makeArrowView(ns)}, nil
	}
	listAgg := func(context.Context) ([]domain.Namespace, error) {
		return []domain.Namespace{ns}, nil
	}

	w := &mocks.Wizard{}
	recoverTransients(context.Background(), listArrows, listAgg, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State,
		"a namespace in both sources must be recovered exactly once to absent")
}

func seedSurface(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	rt, err := ax.Get(context.Background(), ns.String())
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.SetSurface{
		Namespace:   ns,
		ExecutionID: rt.Execution.ID,
		Surface:     domainRuntime.Surface{Mode: domainRuntime.SurfaceModeListen, Path: "/"},
	})
	require.NoError(t, err)
	ax.WaitPublish()
}

func recoverWithCloseSurface(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	alive bool,
) []domain.Namespace {
	t.Helper()
	var closed []domain.Namespace
	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{IsTakenFn: func(
		int,
	) bool {
		return alive
	}}
	recoverTransients(
		context.Background(),
		cat.listFn(),
		func(
			context.Context,
		) ([]domain.Namespace, error) {
			return nil, nil
		},
		ax,
		w,
		withHooks(runtimeinternal.CatalogHooks{
			CloseSurface: func(
				ns domain.Namespace,
			) {
				closed = append(closed, ns)
			},
		}),
	)
	ax.WaitPublish()
	return closed
}

func TestRecoverTransients_DeadRunWithSurface_ClosesTheSurface(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)
	seedSurface(t, axRuntime, ns)

	closed := recoverWithCloseSurface(t, axRuntime, ns, false)

	assert.Equal(t, []domain.Namespace{ns}, closed)
	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_LiveRunWithSurface_LeavesTheSurface(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)
	seedSurface(t, axRuntime, ns)

	closed := recoverWithCloseSurface(t, axRuntime, ns, true)

	assert.Empty(t, closed)
}

func TestRecoverTransients_DeadRunWithoutSurface_ClosesNothing(
	t *testing.T,
) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)

	closed := recoverWithCloseSurface(t, axRuntime, ns, false)

	assert.Empty(t, closed)
}

func TestRecover_ARunWhoseStepsHadAllEnded_IsConcludedAsTheSuccessItWas(
	t *testing.T,
) {
	tests := map[string]struct {
		state   domain.ArrowState
		method  string
		want    domain.ArrowState
		stamped string
	}{
		"install":   {domain.ArrowStateInstalling, domain.MethodInstall, domain.ArrowStateReady, "installed"},
		"uninstall": {domain.ArrowStateUninstalling, domain.MethodUninstall, domain.ArrowStateAbsent, "uninstalled"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			steps := plainSteps()
			steps[0].Status = domainRuntime.StepStatusCompleted
			row := rowOf(tc.state, tc.method, 0, steps)
			ax := newTestAsynxRuntime(t)
			_, err := ax.SendWait(t.Context(), seededRow{row: row})
			require.NoError(t, err)
			ended, stop, err := ax.Listen("runtime.ended."+testNs().String(), 1)
			require.NoError(t, err)
			defer stop()
			stamps := &stamps{}

			recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, (&machine{}).wizard(),
				withHooks(stamps.hooks()))

			want := domainRuntime.ArrowRuntime{
				Ref:   testNs(),
				State: tc.want,
				LastReturn: &domainRuntime.Return{
					ExecutionID: "run-1", Method: tc.method, Steps: steps,
					Outcome: domainRuntime.ExecutionOutcomeSuccess,
				},
			}
			assert.Equal(t, want, (<-ended).Aggregate)
			assert.Equal(t, tc.stamped, stamps.said)
		})
	}
}

func TestRecover_AnUpdateWhoseStepsHadAllEnded_IsInterrupted(
	t *testing.T,
) {
	steps := plainSteps()
	steps[0].Status = domainRuntime.StepStatusCompleted

	_, got := recoverRow(t, &machine{}, rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, 0, steps))

	assert.Equal(t, domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateAbsent}, got)
}

type stamps struct {
	said string
}

func (s *stamps) hooks() runtimeinternal.CatalogHooks {
	return runtimeinternal.CatalogHooks{
		MarkInstalled: func(
			context.Context,
			domain.Namespace,
			time.Time,
		) error {
			s.said += "installed"
			return nil
		},
		MarkUninstalled: func(
			context.Context,
			domain.Namespace,
		) error {
			s.said += "uninstalled"
			return nil
		},
	}
}

type refusingStore struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]
	unwritable atomic.Bool
}

func (r *refusingStore) Send(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
	if r.unwritable.Load() {
		return asynxModels.Event[domainRuntime.ArrowRuntime]{}, assert.AnError
	}
	return r.Asynx.Send(ctx, cmd)
}

func (r *refusingStore) SendWait(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
	if r.unwritable.Load() {
		return asynxModels.Event[domainRuntime.ArrowRuntime]{}, assert.AnError
	}
	return r.Asynx.SendWait(ctx, cmd)
}

func finishedInstall() domainRuntime.ArrowRuntime {
	steps := plainSteps()
	steps[0].Status = domainRuntime.StepStatusCompleted
	return rowOf(domain.ArrowStateInstalling, domain.MethodInstall, 0, steps)
}

func hurtWriting(
	store *refusingStore,
	isHurt bool,
) {
	store.unwritable.Store(isHurt)
}

func TestRecover_AFinishedRunTheCatalogCannotTake(
	t *testing.T,
) {
	tests := map[string]struct {
		reason error
		want   domain.ArrowState
	}{
		"it isn't in the catalog":     {asynxModels.ErrValidation, domain.ArrowStateReady},
		"the catalog fails right now": {assert.AnError, domain.ArrowStateInstalling},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.SendWait(t.Context(), seededRow{row: finishedInstall()})
			require.NoError(t, err)
			hooks := runtimeinternal.CatalogHooks{MarkInstalled: failingToStamp(tc.reason)}

			recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, (&machine{}).wizard(),
				withHooks(hooks))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.State)
		})
	}
}

func failingToStamp(
	reason error,
) func(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	return func(
		context.Context,
		domain.Namespace,
		time.Time,
	) error {
		return reason
	}
}

func TestRecover_ProgramsThatOutlivedTheirSteps_AreKnownAlthoughTheRunHadNotEnded(
	t *testing.T,
) {
	ax := newTestAsynxRuntimeForHooks(t)
	seedInstallingRuntimeForHooks(t, ax, testNs())
	killed, kill := context.WithCancel(t.Context())
	kill()
	exec := newFakeExecution("")
	exec.emit(wizard.Event{Kind: wizard.EventKindUnended, Process: started(43)})
	exec.emit(wizard.Event{Kind: wizard.EventKindUnended, Process: started(44)})
	runtimeinternal.DrainExecution(killed, exec, testNs().String(), testExecutionID, domain.MethodInstall,
		noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, ax)

	recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, (&machine{}).wizard())

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
	assert.Equal(t, domainRuntime.Processes{started(43), started(44)}, got.Unended)
}

func TestRecover_AnEndThatCouldNotBeWritten_IsPutRightByTheNextStart(
	t *testing.T,
) {
	tests := map[string]struct {
		row    domainRuntime.ArrowRuntime
		method string
		want   domain.ArrowState
	}{
		"a finished install": {finishedInstall(), domain.MethodInstall, domain.ArrowStateReady},
		"a program that ended": {
			withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false),
			domain.MethodExecute, domain.ArrowStateReady,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			store := &refusingStore{Asynx: newTestAsynxRuntime(t)}
			_, err := store.SendWait(t.Context(), seededRow{row: tc.row})
			require.NoError(t, err)
			exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
			exec.close()
			hurtWriting(store, true)
			runtimeinternal.DrainExecution(t.Context(), exec, testNs().String(), tc.row.Execution.ID, tc.method,
				noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, store)
			left, err := store.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.row.State, left.State)
			hurtWriting(store, false)

			recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, store, (&machine{}).wizard(),
				withHooks((&stamps{}).hooks()))

			got, err := store.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.State)
			assert.Nil(t, got.Execution)
		})
	}
}
