package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

// mockCatalog is a minimal list-only catalog stub for crash recovery tests.
type mockCatalog struct {
	listResult []models.ArrowView
	listErr    error
}

func (m *mockCatalog) listFn() func(ctx context.Context) ([]models.ArrowView, error) {
	return func(ctx context.Context) ([]models.ArrowView, error) {
		return m.listResult, m.listErr
	}
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

func newTestAsynxRuntime(t *testing.T) asynx.Asynx[domainRuntime.ArrowRuntime] {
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

func makeArrowView(ns domain.Namespace) models.ArrowView {
	return models.ArrowView{
		Namespace: ns.BareNamespace(),
		Metadata:  domain.Arrow{Namespace: ns},
		Versions: []models.VersionView{
			{Namespace: ns, State: domain.ArrowStateAbsent},
		},
	}
}

// ─── RecoverTransients tests ─────────────────────────────────────────────────

func TestRecoverTransients_ListError_ReturnsEarly(t *testing.T) {
	cat := &mockCatalog{listErr: assert.AnError}
	axRuntime := newTestAsynxRuntime(t)
	w := &mocks.Wizard{}

	// Should not panic; list error returns early
	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
}

func TestRecoverTransients_NoItems_Noop(t *testing.T) {
	cat := &mockCatalog{listResult: nil}
	axRuntime := newTestAsynxRuntime(t)
	w := &mocks.Wizard{}

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	// Nothing should crash
}

func TestRecoverTransients_StableState_Nothing(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)

	// Seed a ready runtime
	_, err := axRuntime.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = axRuntime.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)

	// State should remain ready
	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_InstallingState_RecoverInterrupted(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedInstallingRuntime(t, axRuntime, ns)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)

	// Must eventually settle — give goroutines time to complete
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	// Installing → Absent (recovery mapping)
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

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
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

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_RunningWithNoPID_RecoverInterrupted(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	// Run without PID
	seedRunningRuntime(t, axRuntime, ns, 0)

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRecoverTransients_PreloadError_SkipsItem(t *testing.T) {
	ns := testNs()

	// Use a mock runtime that returns an error on Preload
	axRuntime := newTestAsynxRuntime(t)
	// ns doesn't exist in runtime — Preload will fail gracefully since ns has no runtime yet

	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	// Should not crash; namespace with no runtime state is just skipped
	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
}

func TestRecoverTransients_RuntimeGetError_SkipsItem(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)

	// Seed a preloadable entry but with no event (so Get returns ErrNotFound)
	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	// No panic expected
}

// ─── Verify ErrNotFound is properly handled ───────────────────────────────

func TestRecoverTransients_AsynxGetNotFound_SkipsItem(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)

	// Preload something that won't have events — Get will return ErrNotFound
	// but we still need it to be in an "existing aggregate" store
	// Since no events were sent, Get returns ErrNotFound, which skips the item
	cat := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	w := &mocks.Wizard{}

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)

	// Should not have changed anything
	_, err := axRuntime.Get(context.Background(), ns.String())
	assert.True(t, isNotFoundErr(err))
}

// ─── a live process always recovers Detached ──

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

	runtimeinternal.RecoverTransients(context.Background(), cat.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateDetached, got.State)
	assert.Nil(t, got.Execution)
}

func isNotFoundErr(err error) bool {
	return err != nil && (err == asynxModels.ErrNotFound ||
		err.Error() == "asynx: aggregate not found")
}

func TestRecoverTransients_OrphanNotInCatalog_Recovers(t *testing.T) {
	orphan := domain.Namespace("github.com/u/orphan@main")

	axRuntime := newTestAsynxRuntime(t)
	seedInstallingRuntime(t, axRuntime, orphan)

	// Catalog is empty — the orphan is not here
	listArrows := func(context.Context) ([]models.ArrowView, error) {
		return nil, nil
	}
	listAgg := func(context.Context) ([]domain.Namespace, error) {
		return []domain.Namespace{orphan}, nil
	}

	w := &mocks.Wizard{}
	runtimeinternal.RecoverTransients(context.Background(), listArrows, listAgg, axRuntime, w)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), orphan.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State,
		"orphan stuck in installing should be recovered to absent")
}

func TestRecoverTransients_UnionDeduplicates(t *testing.T) {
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
	runtimeinternal.RecoverTransients(context.Background(), listArrows, listAgg, axRuntime, w)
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
	runtimeinternal.RecoverTransients(
		context.Background(),
		cat.listFn(),
		func(
			context.Context,
		) ([]domain.Namespace, error) {
			return nil, nil
		},
		ax,
		w,
		runtimeinternal.WithHooks(runtimeinternal.CatalogHooks{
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

func TestRecoverTransients_DeadRunWithSurface_ClosesTheSurface(t *testing.T) {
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

func TestRecoverTransients_LiveRunWithSurface_LeavesTheSurface(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)
	seedSurface(t, axRuntime, ns)

	closed := recoverWithCloseSurface(t, axRuntime, ns, true)

	assert.Empty(t, closed)
}

func TestRecoverTransients_DeadRunWithoutSurface_ClosesNothing(t *testing.T) {
	ns := testNs()
	axRuntime := newTestAsynxRuntime(t)
	seedRunningRuntime(t, axRuntime, ns, 99999)

	closed := recoverWithCloseSurface(t, axRuntime, ns, false)

	assert.Empty(t, closed)
}

func TestRecoverTransients_TellsWhatAnInterruptedRunLeft(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1.0.0")
	listed := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	testCases := []struct {
		name string
		err  error
		run  domainRuntime.ArrowRuntime
		want []placement.Run
	}{
		{name: "an install", run: cutOff(domain.ArrowStateInstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "an update", run: cutOff(domain.ArrowStateUpdating), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "an uninstall", run: cutOff(domain.ArrowStateUninstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "one that can't be recorded", err: errBoom, run: cutOff(domain.ArrowStateInstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "a stop", run: cutOff(domain.ArrowStateStopping)},
		{name: "a start", run: cutOff(domain.ArrowStateRunning)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.Send(context.Background(), seededRow{row: tc.run})
			require.NoError(t, err)
			apps := &placedApps{err: tc.err}

			hooks := runtimeinternal.WithHooks(runtimeinternal.CatalogHooks{Placement: apps, Drains: shutdown.NewGroup()})

			runtimeinternal.RecoverTransients(context.Background(), listed.listFn(), noStored, ax, &mocks.Wizard{}, hooks)

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, apps.interrupted)
			assert.Nil(t, got.Execution, "the row is recovered whatever is recorded of its app")
		})
	}
}

func cutOff(
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       "github.com/user/repo@v1.0.0",
		State:     state,
		Execution: &domainRuntime.Execution{ID: "cut", Method: "cut off", WorkDir: "/tmp/w"},
	}
}

func noStored(
	context.Context,
) ([]domain.Namespace, error) {
	return nil, nil
}
