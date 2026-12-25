package runtimeinternal_test

import (
	"context"
	"sync"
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
	surfacecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/surface"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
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
	_, err = ax.Send(context.Background(), surfacecmds.Set{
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
		"update":    {domain.ArrowStateUpdating, domain.MethodUpdate, domain.ArrowStateReady, ""},
		"uninstall": {domain.ArrowStateUninstalling, domain.MethodUninstall, domain.ArrowStateAbsent, "uninstalled"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			steps := plainSteps()
			steps[0].Status = domainRuntime.StepStatusCompleted
			row := rowOf(tc.state, tc.method, 0, steps)
			row.Execution.JobID = "job-1"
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
				Ref:       testNs(),
				State:     tc.want,
				NeedsLeft: tc.method == domain.MethodUninstall,
				LastReturn: &domainRuntime.Return{
					ExecutionID: "run-1", Method: tc.method, JobID: "job-1", Steps: steps,
					Outcome: domainRuntime.ExecutionOutcomeSuccess,
				},
			}
			want.LastJobReturn = want.LastReturn
			assert.Equal(t, want, (<-ended).Aggregate)
			assert.Equal(t, tc.stamped, stamps.said)
		})
	}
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
	unreadable atomic.Bool
	unwritable atomic.Bool
}

func (r *refusingStore) Preload(
	ctx context.Context,
	id string,
) error {
	if r.unreadable.Load() {
		return sqlite.ErrRead
	}
	return r.Asynx.Preload(ctx, id)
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

func TestRecover_WhatCannotBeReadOrWrittenYet_IsSettledLater(
	t *testing.T,
) {
	cutOff := rowOf(domain.ArrowStateInstalling, domain.MethodInstall, 0, plainSteps())
	tests := map[string]struct {
		row  domainRuntime.ArrowRuntime
		hurt func(store *refusingStore, isHurt bool)
		want domain.ArrowState
	}{
		"the row can't be read":             {finishedInstall(), hurtReading, domain.ArrowStateReady},
		"the end of a finished run":         {finishedInstall(), hurtWriting, domain.ArrowStateReady},
		"the interruption of a cut-off run": {cutOff, hurtWriting, domain.ArrowStateAbsent},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			store := &refusingStore{Asynx: newTestAsynxRuntime(t)}
			_, err := store.SendWait(t.Context(), seededRow{row: tc.row})
			require.NoError(t, err)
			tc.hurt(store, true)
			recovery := recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, store, (&machine{}).wizard(),
				withHooks((&stamps{}).hooks()))
			require.Error(t, onlyError(recovery.Resume(t.Context())))
			require.Error(t, recovery.Settle(t.Context(), testNs()))

			tc.hurt(store, false)

			require.NoError(t, recovery.Settle(t.Context(), testNs()))
			hasSettled, err := recovery.Resume(t.Context())
			require.NoError(t, err)
			assert.True(t, hasSettled)
			hasSettled, err = recovery.Resume(t.Context())
			require.NoError(t, err)
			assert.False(t, hasSettled)
			got, err := store.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.State)
		})
	}
}

func hurtReading(
	store *refusingStore,
	isHurt bool,
) {
	store.unreadable.Store(isHurt)
}

func hurtWriting(
	store *refusingStore,
	isHurt bool,
) {
	store.unwritable.Store(isHurt)
}

func TestRecover_WhatWasStillToBeTakenAway_IsTakenAtTheNextStart(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	_, err := ax.SendWait(t.Context(), seededRow{row: rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, 0, plainSteps())})
	require.NoError(t, err)
	catalog := &mockCatalog{listResult: catalogueOf(domain.Arrow{})}
	taken := []domain.Namespace{}
	start := func(
		outcome error,
	) domainRuntime.ArrowRuntime {
		recoverTransients(t.Context(), catalog.listFn(), onlyTestNs, ax, (&machine{}).wizard(),
			withTakenAway(noting(&taken, outcome)))
		row, err := ax.Get(t.Context(), testNs().String())
		require.NoError(t, err)
		return row
	}

	died := start(assert.AnError)
	settled := start(nil)
	after := start(nil)

	assert.Equal(t, []domain.Namespace{testNs(), testNs()}, taken)
	assert.True(t, died.NeedsLeft)
	assert.False(t, settled.NeedsLeft)
	assert.Equal(t, settled, after)
}

func TestRecover_AWriteThatIsDoneAgain_DoesNotFollowTheProgramTwice(
	t *testing.T,
) {
	row := withSide(withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false))
	store, attached := &refusingStore{Asynx: newTestAsynxRuntime(t)}, []domainRuntime.Process{}
	_, err := store.SendWait(t.Context(), seededRow{row: row})
	require.NoError(t, err)
	w := (&machine{alive: map[int]bool{arrowPID: true}}).wizard()
	w.AttachFn = func(
		_ context.Context,
		process domainRuntime.Process,
	) wizard.Execution {
		attached = append(attached, process)
		exec := newFakeExecution("")
		exec.close()
		return exec
	}
	drains := shutdown.NewGroup()
	hurtWriting(store, true)
	recovery := recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, store, w,
		withHooks(runtimeinternal.CatalogHooks{Drains: drains}))
	require.Error(t, recovery.Settle(t.Context(), testNs()))
	hurtWriting(store, false)

	require.NoError(t, recovery.Settle(t.Context(), testNs()))

	got, err := store.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, []domainRuntime.Process{*row.Process}, attached)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.Nil(t, got.SideRun)
	require.NoError(t, drains.Stop(t.Context()))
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

			recovery := recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, (&machine{}).wizard(),
				withHooks(hooks))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.State)
			assert.Equal(t, tc.want == domain.ArrowStateReady, onlyError(recovery.Resume(t.Context())) == nil)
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

func TestRecover_AWriteThatIsDoneAgain_DoesNotWaitForWhoHearsIt(
	t *testing.T,
) {
	store, heard, goOn := &refusingStore{Asynx: newTestAsynxRuntime(t)}, make(chan struct{}), make(chan struct{})
	row := rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, twoSteps())
	_, err := store.SendWait(t.Context(), seededRow{row: row})
	require.NoError(t, err)
	_, err = store.Subscribe("runtime.ended."+testNs().String(), func(
		ctx context.Context,
		_ asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		assert.False(t, later.HoldsTurn(ctx), "who hears it holds nothing")
		close(heard)
		<-goOn
	})
	require.NoError(t, err)
	drains := lingering{Group: shutdown.NewGroup(), left: &sync.WaitGroup{}}
	hurtWriting(store, true)
	recovery := recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, store,
		(&machine{alive: map[int]bool{stepPID: true}, stuck: true}).wizard(),
		withHooks(runtimeinternal.CatalogHooks{Drains: drains}))
	drains.left.Wait()
	hurtWriting(store, false)

	require.NoError(t, recovery.Settle(t.Context(), testNs()))

	<-heard
	close(goOn)
	got, err := store.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
	assert.Len(t, got.Unended, 1)
}

func TestPutOff_WakesWhoSettlesIt(
	t *testing.T,
) {
	var recovery runtimeinternal.Recovery
	ax, woken, failures := newTestAsynxRuntime(t), 0, 2
	recovery = recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, (&machine{}).wizard(),
		withLateEnds(func(context.Context) { woken++ }))
	var write func(ctx context.Context)
	write = func(
		ctx context.Context,
	) {
		failures--
		recovery.PutOff(ctx, testNs(), map[bool]error{true: assert.AnError}[failures > 0], write)
	}

	recovery.PutOff(t.Context(), testNs(), asynxModels.ErrValidation, write)
	assert.Zero(t, woken, "a refusal isn't tried again")
	recovery.PutOff(t.Context(), testNs(), assert.AnError, write)

	require.ErrorIs(t, recovery.Settle(t.Context(), testNs()), assert.AnError)
	assert.Equal(t, 1, woken, "who settles it knows that it failed")
	require.NoError(t, recovery.Settle(t.Context(), testNs()))
}

func TestRecover_AFinishedRunThatLeftItsRow_StampsNothing(
	t *testing.T,
) {
	store := newTestAsynxRuntime(t)
	_, err := store.SendWait(t.Context(), seededRow{row: finishedInstall()})
	require.NoError(t, err)
	recovery := recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, store, (&machine{}).wizard(),
		withHooks(runtimeinternal.CatalogHooks{MarkInstalled: failingToStamp(assert.AnError)}))
	require.Error(t, onlyError(recovery.Resume(t.Context())))
	_, err = store.SendWait(t.Context(), seededRow{row: domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateAbsent}})
	require.NoError(t, err)

	assert.NoError(t, onlyError(recovery.Resume(t.Context())))
}

type slowRow struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]
	id    string
	asked chan struct{}
	goOn  chan struct{}
}

func (s *slowRow) Preload(
	ctx context.Context,
	id string,
) error {
	if id == s.id {
		close(s.asked)
		<-s.goOn
	}
	return s.Asynx.Preload(ctx, id)
}

func TestRecover_AnOrderThatComesInBetween_TellsNothingBeforeEveryRowWasLookedAt(
	t *testing.T,
) {
	store := &slowRow{Asynx: newTestAsynxRuntime(t), id: "z/last@v1", asked: make(chan struct{}), goOn: make(chan struct{})}
	gone := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateAbsent, NeedsLeft: true}
	_, err := store.SendWait(t.Context(), seededRow{row: gone})
	require.NoError(t, err)
	taken := make(chan domain.Namespace, 1)
	recovery := runtimeinternal.NewRecovery(store, (&machine{}).wizard(), runtimeinternal.CatalogHooks{})
	over := make(chan struct{})
	go func() {
		defer close(over)
		recovery.RecoverTransients(t.Context(), (&mockCatalog{}).listFn(), testNsAnd("z/last@v1"),
			func(context.Context) {},
			func(_ context.Context, ns domain.Namespace) error {
				taken <- ns
				return nil
			})
	}()
	<-store.asked

	require.NoError(t, recovery.Settle(t.Context(), testNs()))
	recovery.PutOff(t.Context(), "a/other@v1", assert.AnError, func(context.Context) {})
	assert.Empty(t, taken)

	close(store.goOn)
	<-over
	assert.Equal(t, testNs(), <-taken)
}

func testNsAnd(
	other domain.Namespace,
) func(context.Context) ([]domain.Namespace, error) {
	return func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{testNs(), other}, nil }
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

func TestPutOff_AProgramFollowedFromARepeatedWrite_WakesAgainWhenItsEndFails(
	t *testing.T,
) {
	store, woken := &refusingStore{Asynx: newTestAsynxRuntime(t)}, make(chan struct{}, 8)
	row := withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false)
	_, err := store.SendWait(t.Context(), seededRow{row: row})
	require.NoError(t, err)
	hurtReading(store, true)
	drains, w, exec := shutdown.NewGroup(), (&machine{alive: map[int]bool{arrowPID: true}}).wizard(), newFakeExecution(domainRuntime.ExecutionOutcomeUnknown)
	w.AttachFn = func(context.Context, domainRuntime.Process) wizard.Execution { return exec }
	recovery := recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, store, w,
		withHooks(runtimeinternal.CatalogHooks{Drains: drains}), withLateEnds(func(context.Context) { woken <- struct{}{} }))
	hurtReading(store, false)
	require.NoError(t, recovery.Settle(t.Context(), testNs()))

	hurtWriting(store, true)
	exec.close()

	<-woken
	require.NoError(t, drains.Stop(t.Context()))
	require.Error(t, recovery.Settle(t.Context(), testNs()))
}

func onlyError(
	_ bool,
	err error,
) error {
	return err
}
