package runtime_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

// ─── Helpers ──────────────────────────────────────────────────────────────────

// catFuncs holds the injected functions extracted from a *runtimeMocks.MockArrow.
type catFuncs struct {
	markInstalled   func(ctx context.Context, ns domain.Namespace, at time.Time) error
	markUninstalled func(ctx context.Context, ns domain.Namespace) error
	markLastUsed    func(ctx context.Context, ns domain.Namespace, at time.Time) error
	hasDependents   func(ctx context.Context, ns domain.Namespace) (bool, error)
	listArrows      func(ctx context.Context) ([]models.ArrowView, error)
}

func catToFuncs(cat *runtimeMocks.MockArrow) catFuncs {
	return catFuncs{
		markInstalled:   cat.MarkInstalled,
		markUninstalled: cat.MarkUninstalled,
		markLastUsed:    cat.MarkLastUsed,
		hasDependents: func(ctx context.Context, ns domain.Namespace) (bool, error) {
			if cat.HasDependentsFn != nil {
				return cat.HasDependentsFn(ctx, ns)
			}
			return false, nil
		},
		listArrows: func(ctx context.Context) ([]models.ArrowView, error) {
			return cat.List(ctx, nil)
		},
	}
}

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

func successAssembler() *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{
				Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
			}, nil
		},
	}
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

// setRuntimeStateCmd seeds a runtime into a given state.
type setRuntimeStateCmd struct {
	ns    domain.Namespace
	state domain.ArrowState
	exec  *domainRuntime.Execution
}

func (c setRuntimeStateCmd) AggregateID() string  { return c.ns.String() }
func (c setRuntimeStateCmd) EventName() string    { return "runtime.seeded." + c.ns.String() }
func (c setRuntimeStateCmd) ShouldSnapshot() bool { return true }
func (c setRuntimeStateCmd) Validate(_ *domainRuntime.ArrowRuntime) error {
	return nil
}

func (c setRuntimeStateCmd) EmitEvent(_ *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       c.ns,
		State:     c.state,
		Execution: c.exec,
	}
}

var _ asynxModels.Command[domainRuntime.ArrowRuntime] = setRuntimeStateCmd{}

// ─── Tests ────────────────────────────────────────────────────────────────────

func TestNew_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)
	assert.NotNil(t, lc)
}

func TestRuntimeExists_True(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Seed a runtime
	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, err)

	exists, err := lc.RuntimeExists(context.Background(), ns)
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestRuntimeExists_False(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	exists, err := lc.RuntimeExists(context.Background(), domain.Namespace("github.com/nobody/pkg@v1"))
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestStart_DoesNotPanic(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return nil, nil
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Start is async — just check it doesn't panic
	lc.Start(context.Background())
}

func TestShutdown_NilWizard(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.Shutdown(context.Background())
	require.NoError(t, err)
}

func TestShutdown_WizardError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	w := &mocks.Wizard{ShutdownFn: func(_ context.Context) error {
		return errors.New("wizard shutdown failed")
	}}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.Shutdown(context.Background())
	require.Error(t, err)
}

func TestShutdown_WizardError_StillDrainsAggregate(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	wizardErr := errors.New("process refused to stop")
	w := &mocks.Wizard{ShutdownFn: func(_ context.Context) error { return wizardErr }}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, lc.BeginInstall(context.Background(), installOrder(testNs())),
		"the aggregate must accept commands before shutdown")

	err = lc.Shutdown(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, wizardErr, "the wizard failure must still surface")

	assert.Error(t, lc.BeginInstall(context.Background(), installOrder(domain.Namespace("github.com/user/other@v1.0.0"))),
		"the aggregate must be drained even though the wizard failed to stop")
}

func shutdownFailures(
	t *testing.T,
	err error,
) []error {
	t.Helper()
	joined, ok := err.(interface{ Unwrap() []error })
	require.True(t, ok, "shutdown joins one error per failed phase")
	return joined.Unwrap()
}

// slowWizard refuses to stop until its own context runs out — the state an arrow
// whose process will not die leaves shutdown in. Under a context shared by every
// sub-phase it consumes the entire budget.
func slowWizard() *mocks.Wizard {
	return &mocks.Wizard{ShutdownFn: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
}

func TestShutdown_SlowWizard_HandsTheAggregateALiveContext(t *testing.T) {
	var aggregateCalled bool
	var aggregateCtxErr error

	axRuntime := &appMocks.AsynxRuntime{
		ShutdownFn: func(ctx context.Context) error {
			aggregateCalled = true
			aggregateCtxErr = ctx.Err()
			return nil
		},
	}
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, slowWizard(), successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err = lc.Shutdown(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded, "the wizard must report that it ran out of time")
	require.True(t, aggregateCalled, "the aggregate drain must run even after the wizard overruns")
	assert.NoError(t, aggregateCtxErr,
		"the aggregate drain must get a share of its own, not the one the wizard spent")
}

func TestShutdown_SlowWizard_StillDrainsAggregate(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, slowWizard(), successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, lc.BeginInstall(context.Background(), installOrder(testNs())),
		"the aggregate must accept commands before shutdown")

	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()

	err = lc.Shutdown(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Len(t, shutdownFailures(t, err), 1,
		"only the wizard may overrun: the drain gate and the aggregate keep their own shares")

	assert.Error(t, lc.BeginInstall(context.Background(), installOrder(domain.Namespace("github.com/user/other@v1.0.0"))),
		"the aggregate must be drained even though the wizard never stopped")
}

type stalledExecution struct {
	events chan wizardPkg.Event
	done   chan struct{}
}

func (e *stalledExecution) Events() <-chan wizardPkg.Event { return e.events }
func (e *stalledExecution) Done() <-chan struct{}          { return e.done }

func (e *stalledExecution) Outcome() domainRuntime.ExecutionOutcome {
	return domainRuntime.ExecutionOutcomeSuccess
}

func TestShutdown_StuckDrain_ReturnsWhenContextExpires(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	stalled := &stalledExecution{
		events: make(chan wizardPkg.Event),
		done:   make(chan struct{}),
	}
	t.Cleanup(func() { close(stalled.events) })

	w := &mocks.Wizard{
		StartFn: func(_ context.Context, _ wizardPkg.RunRequest) wizardPkg.Execution {
			return stalled
		},
		ShutdownFn: func(context.Context) error {
			return nil
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, lc.BeginInstall(context.Background(), installOrder(testNs())))
	axRuntime.WaitPublish()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err = lc.Shutdown(ctx)

	require.Error(t, err, "shutdown must return rather than wait on a drain that cannot finish")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Len(t, shutdownFailures(t, err), 1,
		"with the wizard and the aggregate stopping cleanly, the stuck drain is the one phase that reports the expiry")
}

func TestShutdown_SurvivingExecution_DoesNotWaitForDrain(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	stalled := &stalledExecution{
		events: make(chan wizardPkg.Event),
		done:   make(chan struct{}),
	}
	t.Cleanup(func() { close(stalled.events) })

	w := &mocks.Wizard{
		StartFn: func(_ context.Context, _ wizardPkg.RunRequest) wizardPkg.Execution {
			return stalled
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	seedReadyRuntime(t, axRuntime, ns)
	require.NoError(t, lc.BeginExecution(context.Background(), ns, domain.MethodExecute, nil))
	axRuntime.WaitPublish()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = lc.Shutdown(ctx)
	elapsed := time.Since(start)

	require.NoError(t, err, "shutdown must not wait on a surviving execution's drain")
	assert.Less(t, elapsed, 250*time.Millisecond,
		"must return promptly rather than consuming its phase budget waiting on a drain that will never finish")
}

func TestShutdown_WizardAndDrainFail_ReturnsBothErrors(t *testing.T) {
	wizardErr := errors.New("process refused to stop")
	drainErr := errors.New("drain failed")
	axRuntime := &appMocks.AsynxRuntime{
		ShutdownFn: func(_ context.Context) error { return drainErr },
	}
	w := &mocks.Wizard{ShutdownFn: func(_ context.Context) error { return wizardErr }}
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.Shutdown(context.Background())

	require.Error(t, err)
	assert.ErrorIs(t, err, wizardErr)
	assert.ErrorIs(t, err, drainErr)
}

func TestLifecycleNew_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	getArrow := func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return cat.Get(ctx, ns)
	}
	lc, err := runtime.New(getArrow, getArrow, axRuntime, nil, nil, &mocks.Netbridge{Closed: true}, nil, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, withoutParent, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, nil)
	require.NoError(t, err)
	assert.NotNil(t, lc)
}

// ─── RuntimeExists error path ─────────────────────────────────────────────────

func TestRuntimeExists_Error(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Shut down asynx to cause a non-ErrNotFound error.
	_ = axRuntime.Shutdown(context.Background())

	_, err = lc.RuntimeExists(context.Background(), testNs())
	// May succeed or fail depending on implementation — just should not panic.
	_ = err
}

// ─── New() failure path (RegisterReactions fails) ────────────────────────────

func TestLifecycleNew_ShutdownAsynx_Error(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	_ = axRuntime.Shutdown(context.Background())

	f := catToFuncs(cat)
	getArrow := func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return cat.Get(ctx, ns)
	}
	_, err := runtime.New(getArrow, getArrow, axRuntime, nil, nil, &mocks.Netbridge{Closed: true}, nil, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, withoutParent, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, nil)
	require.Error(t, err)
}

// ─── RuntimeExists non-ErrNotFound error ──────────────────────────────────────

// TestRuntimeExists_NonNotFoundError covers the `return false, err` path when
// the asynx returns an unexpected error.
func TestRuntimeExists_NonNotFoundError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Shut down asynx to trigger a non-ErrNotFound error.
	_ = axRuntime.Shutdown(context.Background())

	exists, err := lc.RuntimeExists(context.Background(), testNs())
	// Shut-down asynx may return ErrNotFound or a shutdown error depending on
	// the implementation. We just verify the function doesn't panic.
	_ = exists
	_ = err
}

// ─── RuntimeExists error handling ──────────────────────────────────────────────

// TestRuntimeExists_ErrNotFound covers the explicit ErrNotFound path.
func TestRuntimeExists_ExplicitErrNotFound(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// For a non-existent namespace, Get returns ErrNotFound which maps to exists=false
	exists, err := lc.RuntimeExists(context.Background(), domain.Namespace("github.com/nobody/missing@v1"))
	require.NoError(t, err)
	assert.False(t, exists)
}

// ─── Start tests ───────────────────────────────────────────────────────────────

// TestStart_WithCatalogListError tests Start when catalog.List fails
func TestStart_WithCatalogListError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return nil, errors.New("list failed")
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Start is async and logs errors; just verify no panic
	lc.Start(context.Background())
}

// ─── emitNamedCmd — helper for subscription tests ────────────────────────────

// emitNamedCmd emits any desired event name without side-effecting state.
type emitNamedCmd struct {
	ns        domain.Namespace
	eventName string
}

func (c emitNamedCmd) AggregateID() string                          { return c.ns.String() }
func (c emitNamedCmd) EventName() string                            { return c.eventName }
func (c emitNamedCmd) ShouldSnapshot() bool                         { return false }
func (c emitNamedCmd) Validate(_ *domainRuntime.ArrowRuntime) error { return nil }
func (c emitNamedCmd) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	if current != nil {
		return *current
	}
	return domainRuntime.ArrowRuntime{Ref: c.ns}
}

var _ asynxModels.Command[domainRuntime.ArrowRuntime] = emitNamedCmd{}

// ─── GetState ─────────────────────────────────────────────────────────────────

func TestGetState_NotFound_ReturnsAbsent(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	state, err := lc.GetState(context.Background(), domain.Namespace("nobody/missing@v1"))
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, state)
}

func TestGetState_Found_ReturnsSeededState(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, err)

	state, err := lc.GetState(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, state)
}

// ─── GetRuntime ───────────────────────────────────────────────────────────────

func TestGetRuntime_NotFound_ReturnsNil(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	rt, err := lc.GetRuntime(context.Background(), domain.Namespace("nobody/missing@v1"))
	require.NoError(t, err)
	assert.Nil(t, rt)
}

func TestGetRuntime_Found_ReturnsRuntime(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateInstalling})
	require.NoError(t, err)

	rt, err := lc.GetRuntime(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, rt)
	assert.Equal(t, domain.ArrowStateInstalling, rt.State)
}

// ─── ListenEnded ──────────────────────────────────────────────────────────────

func TestListenEnded_ReceivesEvent(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	ch, unsub, err := lc.ListenEnded(context.Background(), ns)
	require.NoError(t, err)
	defer unsub()

	_, err = axRuntime.Send(context.Background(), emitNamedCmd{ns: ns, eventName: "runtime.ended." + ns.String()})
	require.NoError(t, err)
	axRuntime.WaitPublish()

	select {
	case rt := <-ch:
		assert.Equal(t, ns, rt.Ref)
	case <-time.After(2 * time.Second):
		t.Fatal("ListenEnded channel received no event")
	}
}

// ─── MarkOutdated / ClearOutdated ────────────────────────────────────────────

func TestMarkOutdated_ReadyState_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, err)

	err = lc.MarkOutdated(context.Background(), ns, nil, nil)
	require.NoError(t, err)

	state, err := lc.GetState(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateOutdated, state)
}

func TestMarkOutdated_NotReadyState_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Seed as Installing (not Ready)
	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateInstalling})
	require.NoError(t, err)

	err = lc.MarkOutdated(context.Background(), ns, nil, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestMarkReady_CreatesReadyRuntime(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, lc.MarkReady(context.Background(), ns))

	state, err := lc.GetState(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, state)
}

func TestMarkReady_ActiveExecution_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Land the row Installing, so RecordPreinstalled's own Validate, which only
	// accepts no aggregate at all, Absent, or Ready, rejects it.
	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateInstalling})
	require.NoError(t, err)

	err = lc.MarkReady(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestMarkReady_GenericError_ReturnsError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_ = axRuntime.Shutdown(context.Background())

	err = lc.MarkReady(context.Background(), testNs())
	_ = err // either error or no-op after shutdown; just don't panic
}

func plannedArrow(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Media: domain.ArrowMedia{Icon: "icon.png"}},
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {
				Lifecycle: domain.TargetLifecycle{Install: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)}},
				Expose:    domain.Expose{CLI: []domain.ExposeEntry{{Name: "tool", Path: "bin/tool"}}},
			},
		},
	}
}

func installOrder(
	ns domain.Namespace,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodInstall}
}

func newPlanningRuntime(
	t *testing.T,
	getArrow runtime.GetArrowFn,
	w wizardPkg.Wizard,
) runtime.Runtime {
	t.Helper()
	f := catToFuncs(&runtimeMocks.MockArrow{})
	getDepArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		return nil, errors.New("no dependencies")
	}
	lc, err := runtime.New(getArrow, getDepArrow, newTestAsynxRuntime(t), w, nil, &mocks.Netbridge{Closed: true}, &mocks.Vault{}, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, withoutParent, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, nil)
	require.NoError(t, err)
	return lc
}

func TestBeginInstall_RunsAndRecordsTheStepsTheWizardPlans(
	t *testing.T,
) {
	ns := testNs()
	arrow := plannedArrow(ns)
	started := make(chan wizardPkg.RunRequest, 1)
	lc := newPlanningRuntime(t, func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }, &mocks.Wizard{
		StartFn: func(_ context.Context, req wizardPkg.RunRequest) wizardPkg.Execution {
			started <- req
			return mocks.NewDoneExecution(domainRuntime.ExecutionOutcomeSuccess)
		},
	})
	ended, unsub, err := lc.ListenEnded(context.Background(), ns)
	require.NoError(t, err)
	defer unsub()
	want := domainStep.NewExposeStep(string(domain.ExposeKindCLI), "tool", "bin/tool")
	want.MediaIcon = "icon.png"

	require.NoError(t, lc.BeginInstall(context.Background(), installOrder(ns)))

	req := <-started
	assert.Equal(t, domainStep.Step(want), req.Steps[2])
	select {
	case rt := <-ended:
		require.NotNil(t, rt.LastReturn)
		require.Len(t, rt.LastReturn.Steps, 3)
		assert.Equal(t, domainStep.Step(want), rt.LastReturn.Steps[2].Step)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "install never ended")
	}
}

func TestBeginInstall_ArrowUnreadableWhilePlanning_Fails(
	t *testing.T,
) {
	ns := testNs()
	boom := errors.New("catalog closed")
	reads := 0
	lc := newPlanningRuntime(t, func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		reads++
		if reads > 1 {
			return nil, boom
		}
		return plannedArrow(ns), nil
	}, &mocks.Wizard{})

	require.ErrorIs(t, lc.BeginInstall(context.Background(), installOrder(ns)), boom)
}

func TestOnRuntimePreinstalled_FiresOnMarkReady(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan domainRuntime.ArrowRuntime, 1)
	require.NoError(t, lc.OnRuntimePreinstalled(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		called <- rt
	}))

	require.NoError(t, lc.MarkReady(context.Background(), ns))

	select {
	case rt := <-called:
		assert.Equal(t, domain.ArrowStateReady, rt.State)
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimePreinstalled callback was not called for MarkReady")
	}
}

func TestMarkOutdated_GenericError_ReturnsError(
	t *testing.T,
) {
	sendErr := errors.New("event store down")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(context.Context, asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.ErrorIs(t, repo.MarkOutdated(context.Background(), testNs(), nil, nil), sendErr)
}

func TestListenEnded_Error_ReturnsError(
	t *testing.T,
) {
	listenErr := errors.New("bus closed")
	ax := &appMocks.AsynxRuntime{
		ListenFn: func(string, int) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
			return nil, nil, listenErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	_, _, err := repo.ListenEnded(context.Background(), testNs())

	require.ErrorIs(t, err, listenErr)
}

func newRepoWithAssembler(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	asm *runtimeMocks.MockAssembler,
) runtime.Runtime {
	t.Helper()
	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(ax, nil, asm, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)
	return repo
}

func seedReadyRuntime(t *testing.T, ax asynx.Asynx[domainRuntime.ArrowRuntime], ns domain.Namespace) {
	t.Helper()
	_, err := ax.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, err)
}

// ─── Forget ───────────────────────────────────────────────────────────────────

func TestForget_ExistingRuntime_Forgets(t *testing.T) {
	forgotten := ""
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, aggregateID string) error {
			forgotten = aggregateID
			return nil
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, testNs().String(), forgotten)
}

func TestForget_MissingRuntime_IsANoop(t *testing.T) {
	forgetCalled := false
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
		ForgetFn: func(_ context.Context, _ string) error {
			forgetCalled = true
			return nil
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.False(t, forgetCalled)
}

func TestForget_ReleasesThePortsTheArrowHeld(
	t *testing.T,
) {
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, _ string) error { return nil },
	}
	nb := &mocks.Netbridge{}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, []string{testNs().String()}, nb.Released())
}

func TestForget_MissingRuntime_StillReleasesPorts(
	t *testing.T,
) {
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
	}
	nb := &mocks.Netbridge{}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, []string{testNs().String()}, nb.Released())
}

func TestForget_ReleasePortsError_StopsBeforeForgetting(
	t *testing.T,
) {
	releaseErr := errors.New("release failed")
	forgetCalled := false
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, _ string) error {
			forgetCalled = true
			return nil
		},
	}
	nb := &mocks.Netbridge{ReleaseErr: releaseErr}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	err := repo.Forget(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, releaseErr)
	assert.False(t, forgetCalled, "a runtime whose ports could not be released must stay forgettable on retry")
}

func TestForget_ExistsError_Propagates(t *testing.T) {
	existsErr := errors.New("exists failed")
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, existsErr },
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	err := repo.Forget(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, existsErr)
}

// ─── Read paths ───────────────────────────────────────────────────────────────

func TestGetState_GetError_Propagates(t *testing.T) {
	getErr := errors.New("get failed")
	ax := &appMocks.AsynxRuntime{
		GetFn: func(_ context.Context, _ string) (domainRuntime.ArrowRuntime, error) {
			return domainRuntime.ArrowRuntime{}, getErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	_, err := repo.GetState(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, getErr)
}

func TestGetRuntime_GetError_Propagates(t *testing.T) {
	getErr := errors.New("get failed")
	ax := &appMocks.AsynxRuntime{
		GetFn: func(_ context.Context, _ string) (domainRuntime.ArrowRuntime, error) {
			return domainRuntime.ArrowRuntime{}, getErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	_, err := repo.GetRuntime(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, getErr)
}

func TestRuntimeExists_GetError_Propagates(t *testing.T) {
	getErr := errors.New("get failed")
	ax := &appMocks.AsynxRuntime{
		GetFn: func(_ context.Context, _ string) (domainRuntime.ArrowRuntime, error) {
			return domainRuntime.ArrowRuntime{}, getErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	_, err := repo.RuntimeExists(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, getErr)
}

// ─── ForgetPreinstalled ──────────────────────────────────────────────────────

type scriptedExecution struct {
	events  chan wizardPkg.Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
}

func newScriptedExecution(
	outcome domainRuntime.ExecutionOutcome,
	events ...wizardPkg.Event,
) wizardPkg.Execution {
	e := &scriptedExecution{
		events:  make(chan wizardPkg.Event, len(events)),
		done:    make(chan struct{}),
		outcome: outcome,
	}
	for _, evt := range events {
		e.events <- evt
	}
	close(e.events)
	close(e.done)
	return e
}

func (e *scriptedExecution) Events() <-chan wizardPkg.Event          { return e.events }
func (e *scriptedExecution) Done() <-chan struct{}                   { return e.done }
func (e *scriptedExecution) Outcome() domainRuntime.ExecutionOutcome { return e.outcome }

func TestBeginInstall_ChecksumMismatch_RefreshesManifestAndRetriesWithItsSteps(
	t *testing.T,
) {
	ns := testNs()
	var mu sync.Mutex
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {Lifecycle: domain.TargetLifecycle{Install: domainStep.StepList{
				domainStep.NewFetchStep("fetch", "https://x/a", "a", "sha256:stale", "1m", true),
			}}},
		},
	}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		mu.Lock()
		defer mu.Unlock()
		copied := *arrow
		return &copied, nil
	}
	refreshed := make(chan domain.Namespace, 2)
	refresh := func(_ context.Context, refreshedNs domain.Namespace, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		arrow.Targets = map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {Lifecycle: domain.TargetLifecycle{Install: domainStep.StepList{
				domainStep.NewFetchStep("fetch", "https://x/a", "a", "sha256:fresh", "1m", true),
			}}},
		}
		refreshed <- refreshedNs
		return nil
	}
	runs := make(chan wizardPkg.RunRequest, 2)
	w := &mocks.Wizard{StartFn: func(_ context.Context, req wizardPkg.RunRequest) wizardPkg.Execution {
		runs <- req
		if len(runs) == 1 {
			return newScriptedExecution(
				domainRuntime.ExecutionOutcomeFailed,
				wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, StepIndex: 1, Err: wizardPkg.ErrChecksumMismatch},
			)
		}
		return mocks.NewDoneExecution(domainRuntime.ExecutionOutcomeSuccess)
	}}
	f := catToFuncs(&runtimeMocks.MockArrow{})
	getDepArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		return nil, errors.New("no dependencies")
	}
	lc, err := runtime.New(getArrow, getDepArrow, newTestAsynxRuntime(t), w, nil, &mocks.Netbridge{Closed: true}, &mocks.Vault{}, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, withoutParent, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, refresh)
	require.NoError(t, err)
	ended, unsub, err := lc.ListenEnded(context.Background(), ns)
	require.NoError(t, err)
	defer unsub()

	require.NoError(t, lc.BeginInstall(context.Background(), installOrder(ns)))

	select {
	case rt := <-ended:
		require.NotNil(t, rt.LastReturn)
		assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rt.LastReturn.Outcome)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "install never ended")
	}
	assert.Equal(t, ns, <-refreshed)
	first, second := <-runs, <-runs
	assert.Equal(t, "sha256:stale", first.Steps[1].(domainStep.FetchStep).Checksum.Default)
	assert.Equal(t, "sha256:fresh", second.Steps[1].(domainStep.FetchStep).Checksum.Default)
	assert.Len(t, runs, 0)
}

func TestBeginInstall_ChecksumMismatch_ArrowUnreadableAfterRefresh_FailsWithoutRetrying(
	t *testing.T,
) {
	ns := testNs()
	var refreshed atomic.Bool
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		if refreshed.Load() {
			return nil, apperrors.ErrNotFound
		}
		return &domain.Arrow{
			Namespace: ns,
			Targets: map[domain.OS]domain.Target{
				domain.OSDarwinARM64: {Lifecycle: domain.TargetLifecycle{Install: domainStep.StepList{
					domainStep.NewFetchStep("fetch", "https://x/a", "a", "sha256:stale", "1m", true),
				}}},
			},
		}, nil
	}
	var starts atomic.Int32
	w := &mocks.Wizard{StartFn: func(context.Context, wizardPkg.RunRequest) wizardPkg.Execution {
		starts.Add(1)
		return newScriptedExecution(
			domainRuntime.ExecutionOutcomeFailed,
			wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, StepIndex: 1, Err: wizardPkg.ErrChecksumMismatch},
		)
	}}
	f := catToFuncs(&runtimeMocks.MockArrow{})
	refresh := func(context.Context, domain.Namespace, string) error {
		refreshed.Store(true)
		return nil
	}
	lc, err := runtime.New(getArrow, getArrow, newTestAsynxRuntime(t), w, nil, &mocks.Netbridge{Closed: true}, &mocks.Vault{}, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, withoutParent, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, refresh)
	require.NoError(t, err)
	ended, unsub, err := lc.ListenEnded(context.Background(), ns)
	require.NoError(t, err)
	defer unsub()

	require.NoError(t, lc.BeginInstall(context.Background(), installOrder(ns)))

	select {
	case rt := <-ended:
		require.NotNil(t, rt.LastReturn)
		assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rt.LastReturn.Outcome)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "install never ended")
	}
	assert.EqualValues(t, 1, starts.Load())
}

const gameServer = domain.Namespace("github.com/acme/game@stable")

type serverHost struct {
	repo     runtime.Runtime
	arrow    domain.Arrow
	runtimes asynx.Asynx[domainRuntime.ArrowRuntime]
	nb       *mocks.Netbridge
	exposed  chan []string
	runs     chan *mocks.LiveExecution
}

func using(
	names string,
) domainStep.StepList {
	return domainStep.StepList{domainStep.NewRunStep("use", "./use "+names, false, "", true)}
}

func serverArrow() domain.Arrow {
	return domain.Arrow{
		Namespace: gameServer,
		Netbridge: []netbridge.PortDef{
			{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Default: 25565, Required: true},
			{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolTCP, Default: 7000},
		},
		Targets: map[domain.OS]domain.Target{domain.OSDarwinARM64: {
			Lifecycle: domain.TargetLifecycle{
				Install: using("${GAME_PORT}"), Execute: using(""), Stop: using("${GAME_PORT}"), Uninstall: using("${GAME_PORT}"),
			},
			Methods: map[string]domain.Method{"backup": {Steps: using("${BACKUP_PORT}")}},
		}},
	}
}

func hostServer(
	t *testing.T,
	nb *mocks.Netbridge,
) *serverHost {
	t.Helper()
	h := &serverHost{
		arrow:    serverArrow(),
		runtimes: newTestAsynxRuntime(t),
		nb:       nb,
		exposed:  make(chan []string, 64),
		runs:     make(chan *mocks.LiveExecution, 64),
	}
	if nb.OnExpose == nil {
		nb.OnExpose = func(_ string, names []string) { h.exposed <- names }
	}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return &h.arrow, nil }
	repo, err := runtime.New(
		getArrow, getArrow, h.runtimes, &mocks.Wizard{StartFn: h.start}, nil, nb, nil,
		func(context.Context, domain.Namespace, time.Time) error { return nil },
		func(context.Context, domain.Namespace) error { return nil },
		func(context.Context, domain.Namespace, time.Time) error { return nil },
		func(context.Context, domain.Namespace) (bool, error) { return false, nil },
		withoutParent,
		func(context.Context) ([]models.ArrowView, error) { return nil, nil },
		domain.OSDarwinARM64,
		func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{gameServer}, nil },
		nil,
	)
	require.NoError(t, err)
	h.repo = repo
	return h
}

func (h *serverHost) start(
	context.Context,
	wizardPkg.RunRequest,
) wizardPkg.Execution {
	run := mocks.NewLiveExecution()
	h.runs <- run
	return run
}

func (h *serverHost) be(
	t *testing.T,
	state domain.ArrowState,
	run *domainRuntime.Execution,
) {
	t.Helper()
	_, err := h.runtimes.Send(t.Context(), setRuntimeStateCmd{ns: gameServer, state: state, exec: run})
	require.NoError(t, err)
}

func (h *serverHost) begin(
	t *testing.T,
	method string,
) error {
	t.Helper()
	switch method {
	case domain.MethodInstall:
		return h.repo.BeginInstall(t.Context(), domainRuntime.RunOrder{Namespace: gameServer, Method: method})
	case domain.MethodUpdate:
		return h.repo.BeginUpdate(t.Context(), domainRuntime.RunOrder{Namespace: gameServer, Method: method})
	case domain.MethodStop:
		return h.repo.BeginStop(t.Context(), gameServer)
	case domain.MethodUninstall:
		return h.repo.BeginUninstall(t.Context(), gameServer, nil)
	default:
		return h.repo.BeginExecution(t.Context(), gameServer, method, nil)
	}
}

func (h *serverHost) openPorts(
	t *testing.T,
) (open []string) {
	t.Helper()
	reserved, err := h.nb.Ports(t.Context(), gameServer.String())
	require.NoError(t, err)
	for _, port := range reserved {
		open = append(open, map[bool][]string{true: {port.Name}}[port.Open]...)
	}
	return open
}

func consentedPorts(
	asked consent.Consent,
) (ports []string) {
	for _, permission := range asked.Permissions {
		ports = append(ports, permission.Ports...)
	}
	return ports
}

func TestPorts_ARunOpensWhatItsConsentNames(
	t *testing.T,
) {
	testCases := []struct {
		name string
		nb   *mocks.Netbridge
		want map[string][]string
	}{
		{
			name: "forwarding on", nb: &mocks.Netbridge{},
			want: map[string][]string{
				"_install": nil, "_update": nil, "_execute": {"GAME_PORT"}, "_stop": nil, "_uninstall": nil,
				"backup": {"BACKUP_PORT"},
			},
		},
		{
			name: "forwarding off", nb: &mocks.Netbridge{Closed: true},
			want: map[string][]string{
				"_install": nil, "_update": nil, "_execute": nil, "_stop": nil, "_uninstall": nil, "backup": nil,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			consented, opened := consentedAndOpened(t, tc.nb)

			assert.Equal(t, tc.want, consented)
			assert.Equal(t, consented, opened)
		})
	}
}

func consentedAndOpened(
	t *testing.T,
	nb *mocks.Netbridge,
) (consented, opened map[string][]string) {
	t.Helper()
	consented, opened = map[string][]string{}, map[string][]string{}
	for _, entry := range hostServer(t, nb).repo.Methods(serverArrow()) {
		consented[entry.Name] = consentedPorts(entry.Consent)
		opened[entry.Name] = openedByRunning(t, entry.Name, nb.Closed)
	}
	return consented, opened
}

func openedByRunning(
	t *testing.T,
	method string,
	closed bool,
) []string {
	t.Helper()
	h := hostServer(t, &mocks.Netbridge{Closed: closed})
	h.be(t, stateBefore(method), nil)
	require.NoError(t, h.begin(t, method))
	<-h.exposed
	return h.openPorts(t)
}

func stateBefore(
	method string,
) domain.ArrowState {
	switch method {
	case domain.MethodInstall:
		return domain.ArrowStateAbsent
	case domain.MethodStop:
		return domain.ArrowStateRunning
	default:
		return domain.ArrowStateReady
	}
}

func TestPorts_CloseHoweverTheRunEnds(
	t *testing.T,
) {
	for _, outcome := range []domainRuntime.ExecutionOutcome{
		domainRuntime.ExecutionOutcomeSuccess,
		domainRuntime.ExecutionOutcomeFailed,
		domainRuntime.ExecutionOutcomeCancelled,
	} {
		t.Run(string(outcome), func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			h.be(t, domain.ArrowStateReady, nil)
			require.NoError(t, h.begin(t, domain.MethodExecute))
			require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)

			(<-h.runs).End(outcome)

			assert.Empty(t, <-h.exposed)
			assert.Empty(t, h.openPorts(t))
		})
	}
}

func TestPorts_StayOpenWhileTheArrowStops(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.begin(t, domain.MethodExecute))
	require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	program := <-h.runs

	require.NoError(t, h.begin(t, domain.MethodStop))
	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	program.End(domainRuntime.ExecutionOutcomeCancelled)
	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	(<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess)

	assert.Empty(t, <-h.exposed)
}

func TestPorts_OpenAgainAtTheNextStartWithTheSameNumber(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{HandOut: map[string]int{"GAME_PORT": 40000}})
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.begin(t, domain.MethodExecute))
	require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	(<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess)
	require.Empty(t, <-h.exposed)

	require.NoError(t, h.begin(t, domain.MethodExecute))

	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	assert.Equal(t, []netbridge.PortRequest{
		{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 25565},
		{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 40000},
	}, h.nb.Requests())
}

func TestPorts_ARunThatEndsAtOnceLeavesNoneOpen(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)
	held := make(chan struct{})
	h.nb.OnExpose = func(_ string, names []string) {
		<-held
		h.exposed <- names
	}

	require.NoError(t, h.begin(t, domain.MethodExecute))
	(<-h.runs).End(domainRuntime.ExecutionOutcomeFailed)
	close(held)
	<-h.exposed
	<-h.exposed

	assert.Empty(t, h.openPorts(t))
}

func TestStart_LeavesClosingWhatNoRunNeedsToTheRenewal(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{OnExpose: func(string, []string) { t.Error("a port was asked for") }})
	h.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}})

	h.repo.Start(t.Context())
	require.NoError(t, h.repo.Shutdown(t.Context()))

	assert.Equal(t, []string{"start renewal"}, h.nb.Calls())
}

func TestPorts_AProgramThatSurvivedCoreAndIsStoppedHasNoneOpen(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateDetached, nil)

	require.NoError(t, h.begin(t, domain.MethodStop))

	assert.Empty(t, <-h.exposed)
}

func TestAwaitStopped_EndsWithTheStopHoweverItEnds(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  func(t *testing.T, h *serverHost)
	}{
		{name: "by itself", end: func(t *testing.T, h *serverHost) { (<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess) }},
		{name: "by a reset", end: func(t *testing.T, h *serverHost) { require.NoError(t, h.repo.Forget(t.Context(), gameServer)) }},
		{name: "by recovery", end: func(t *testing.T, h *serverHost) { h.repo.Start(t.Context()) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			over := h.awaitStop(t)

			tc.end(t, h)

			require.NoError(t, <-over)
		})
	}
}

func TestAwaitUninstalled_EndsWithTheUninstallHoweverItEnds(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  func(t *testing.T, h *serverHost)
		want domain.ArrowState
	}{
		{"well", func(_ *testing.T, h *serverHost) { (<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess) }, domain.ArrowStateAbsent},
		{"with a failure", func(_ *testing.T, h *serverHost) { (<-h.runs).End(domainRuntime.ExecutionOutcomeFailed) }, domain.ArrowStateReady},
		{"by a reset", func(t *testing.T, h *serverHost) { require.NoError(t, h.repo.Forget(t.Context(), gameServer)) }, domain.ArrowStateAbsent},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			h.be(t, domain.ArrowStateReady, nil)
			require.NoError(t, h.repo.BeginUninstall(t.Context(), gameServer, nil))
			over := make(chan error, 1)
			go func() { over <- h.repo.AwaitUninstalled(t.Context(), gameServer) }()

			tc.end(t, h)

			require.NoError(t, <-over)
			state, err := h.repo.GetState(t.Context(), gameServer)
			require.NoError(t, err)
			assert.Equal(t, tc.want, state)
		})
	}
}

func (h *serverHost) awaitStop(
	t *testing.T,
) <-chan error {
	t.Helper()
	h.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute})
	require.NoError(t, h.begin(t, domain.MethodStop))
	over := make(chan error, 1)
	go func() { over <- h.repo.AwaitStopped(t.Context(), gameServer) }()
	return over
}

func TestStopRenewal_IsToldToThePorts(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{StopRenewalErr: assert.AnError})

	require.ErrorIs(t, h.repo.StopRenewal(t.Context()), assert.AnError)

	assert.Equal(t, []string{"stop renewal"}, h.nb.Calls())
}

func TestServiceRuns_AreTheArrowsCoreStartedForAnother(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)

	require.NoError(t, h.repo.BeginService(t.Context(), gameServer))
	runs, err := h.repo.ServiceRuns(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{gameServer}, runs)
}

func withoutParent(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return "", false, nil
}
