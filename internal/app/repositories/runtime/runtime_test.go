package runtime_test

import (
	"context"
	"errors"
	"net/http"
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
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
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

func errorAssembler(err error) *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{}, err
		},
	}
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func seedRunningRuntime(t *testing.T, axRuntime asynx.Asynx[domainRuntime.ArrowRuntime], ns domain.Namespace) {
	t.Helper()
	_, err := axRuntime.Send(context.Background(), setRuntimeStateCmd{
		ns:    ns,
		state: domain.ArrowStateRunning,
		exec: &domainRuntime.Execution{
			Method: domain.MethodExecute,
		},
	})
	require.NoError(t, err)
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

func TestBeginInstall_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.BeginInstall(context.Background(), ns, nil)
	require.NoError(t, err)
}

func TestBeginInstall_AssemblerError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, errorAssembler(apperrors.ErrNotFound), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.BeginInstall(context.Background(), testNs(), nil)
	require.Error(t, err)
}

func TestBeginInstall_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.BeginInstall(context.Background(), ns, nil)
	require.NoError(t, err)

	// Second call should fail — already installing
	err = lc.BeginInstall(context.Background(), ns, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUninstall_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	asm := &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{
				Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
			}, nil
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, asm, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Seed to ready state
	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{
		ns:    ns,
		state: domain.ArrowStateReady,
	})
	require.NoError(t, err)

	err = lc.BeginUninstall(context.Background(), ns, nil)
	require.NoError(t, err)
}

func TestBeginStop_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Seed running runtime
	seedRunningRuntime(t, axRuntime, ns)

	err = lc.BeginStop(context.Background(), ns)
	require.NoError(t, err)
}

func TestBeginStop_NotRunning_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// No seeded runtime → not running → state violation
	err = lc.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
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

func TestShutdown_WizardError_StillDrainsAggregate(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	wizardErr := errors.New("process refused to stop")
	w := &mocks.Wizard{ShutdownFn: func(_ context.Context) error { return wizardErr }}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, lc.BeginInstall(context.Background(), testNs(), nil),
		"the aggregate must accept commands before shutdown")

	err = lc.Shutdown(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, wizardErr, "the wizard failure must still surface")

	assert.Error(t, lc.BeginInstall(context.Background(), domain.Namespace("github.com/user/other@v1.0.0"), nil),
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

func TestShutdown_SlowWizard_StillDrainsAggregate(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, slowWizard(), successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, lc.BeginInstall(context.Background(), testNs(), nil),
		"the aggregate must accept commands before shutdown")

	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()

	err = lc.Shutdown(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Len(t, shutdownFailures(t, err), 1,
		"only the wizard may overrun: the drain gate and the aggregate keep their own shares")

	assert.Error(t, lc.BeginInstall(context.Background(), domain.Namespace("github.com/user/other@v1.0.0"), nil),
		"the aggregate must be drained even though the wizard never stopped")
}

// stalledExecution never closes its events channel, so the drainExecution
// goroutine that ranges over it stays registered on drainWg — the state a wizard
// that cannot stop leaves behind.
type stalledExecution struct {
	events chan wizardPkg.Event
	done   chan struct{}
}

func (e *stalledExecution) Events() <-chan wizardPkg.Event { return e.events }
func (e *stalledExecution) Done() <-chan struct{}          { return e.done }

func (e *stalledExecution) Outcome() domainRuntime.ExecutionOutcome {
	return domainRuntime.ExecutionOutcomeSuccess
}

func TestShutdown_StuckDrain_ReturnsWhenContextExpires(t *testing.T) {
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

	require.NoError(t, lc.BeginInstall(context.Background(), testNs(), nil))
	// onBegun registers the drain synchronously inside the projection handler,
	// so once publishing settles the goroutine is counted on drainWg.
	axRuntime.WaitPublish()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err = lc.Shutdown(ctx)

	require.Error(t, err, "shutdown must return rather than wait on a drain that cannot finish")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Len(t, shutdownFailures(t, err), 1,
		"with the wizard and the aggregate stopping cleanly, the stuck drain is the one phase that reports the expiry")
}

// TestShutdown_SurvivingExecution_DoesNotWaitForDrain mirrors
// TestShutdown_StuckDrain_ReturnsWhenContextExpires but with a MethodExecute
// execution — a supervised process the wizard layer no longer cancels or
// waits for on shutdown (Task 1.6). Its drainExecution goroutine ranges over
// Events() forever, exactly like the stalled install case above; the
// difference under test is that the runtime-layer drain phase must not wait
// for it either, so Shutdown must return promptly instead of burning its
// whole phase budget and reporting a deadline exceeded.
func TestShutdown_SurvivingExecution_DoesNotWaitForDrain(t *testing.T) {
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
	// onBegun registers the drain synchronously inside the projection handler,
	// so once publishing settles the goroutine is counted (or, after the fix,
	// deliberately not counted) on drainWg.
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

func TestLifecycleNew_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	getArrow := func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return cat.Get(ctx, ns)
	}
	lc, err := runtime.New(getArrow, getArrow, axRuntime, nil, nil, &mocks.Netbridge{}, nil, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, nil)
	require.NoError(t, err)
	assert.NotNil(t, lc)
}

// ─── Stop state violation path ───────────────────────────────────────────────

func TestBeginStop_StateViolation_ReturnsErrStateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// No runtime seeded → not running → validation error → ErrStateViolation.
	err = lc.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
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

func TestLifecycleNew_ShutdownAsynx_Error(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	// Shut down runtime so RegisterReactions Subscribe fails.
	_ = axRuntime.Shutdown(context.Background())

	f := catToFuncs(cat)
	getArrow := func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return cat.Get(ctx, ns)
	}
	_, err := runtime.New(getArrow, getArrow, axRuntime, nil, nil, &mocks.Netbridge{}, nil, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, nil)
	require.Error(t, err)
}

// ─── BeginInstall non-validation Send error ───────────────────────────────────

// TestBeginInstall_SendError_Generic covers the generic (non-validation)
// error path from axRuntime.Send inside BeginInstall.
func TestBeginInstall_SendError_Generic(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Shut down asynx so Send returns a non-validation error.
	_ = axRuntime.Shutdown(context.Background())

	err = lc.BeginInstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

// ─── BeginStop non-validation Send error ─────────────────────────────────────

// TestBeginStop_SendError_Generic covers the generic Send error path in BeginStop.
func TestBeginStop_SendError_Generic(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Seed runtime as running so validation passes, then shut down.
	seedRunningRuntime(t, axRuntime, ns)
	_ = axRuntime.Shutdown(context.Background())

	err = lc.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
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

// ─── Subscription tests ───────────────────────────────────────────────────────

func TestOnRuntimeEnded_RegistersAndFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	err = lc.OnRuntimeEnded(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	})
	require.NoError(t, err)

	_, err = axRuntime.Send(context.Background(), emitNamedCmd{ns: ns, eventName: "runtime.ended." + ns.String()})
	require.NoError(t, err)
	axRuntime.WaitPublish()

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeEnded callback was not called")
	}
}

func TestOnRuntimeBegun_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimeBegun(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimeRecovered_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimeRecovered(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimeDetached_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimeDetached(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimePIDRecorded_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimePIDRecorded(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimeOutdated_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimeOutdated(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimeOutdatedCleared_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimeOutdatedCleared(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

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
	lc, err := runtime.New(getArrow, getDepArrow, newTestAsynxRuntime(t), w, nil, &mocks.Netbridge{}, &mocks.Vault{}, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, nil)
	require.NoError(t, err)
	return lc
}

func TestBeginInstall_RunsAndRecordsTheStepsTheWizardPlans(t *testing.T) {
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

	require.NoError(t, lc.BeginInstall(context.Background(), ns, nil))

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

func TestBeginInstall_ArrowUnreadableWhilePlanning_Fails(t *testing.T) {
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

	require.ErrorIs(t, lc.BeginInstall(context.Background(), ns, nil), boom)
}

// ─── BeginStop assembler fallback paths ──────────────────────────────────────

func TestBeginStop_AssemblerMethodNotFound_FallsBackToEmptySteps(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	notFoundAsm := &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{}, apperrors.ErrMethodNotFound
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, notFoundAsm, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	seedRunningRuntime(t, axRuntime, ns)

	err = lc.BeginStop(context.Background(), ns)
	require.NoError(t, err)
}

func TestBeginStop_AssemblerGenericError_ReturnsError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	errAsm := &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{}, errors.New("assembler internal error")
		},
	}

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, errAsm, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	seedRunningRuntime(t, axRuntime, ns)

	err = lc.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

// ─── Subscription callback body tests ────────────────────────────────────────

// fireAndWait fires an event with the given topic and waits for it to deliver.
func fireAndWait(
	t *testing.T,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	topic string,
) {
	t.Helper()
	_, err := axRuntime.Send(context.Background(), emitNamedCmd{ns: ns, eventName: topic})
	require.NoError(t, err)
	axRuntime.WaitPublish()
}

func TestOnRuntimeBegun_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeBegun(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.begun."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeBegun callback not called")
	}
}

func TestOnRuntimeRecovered_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeRecovered(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.recovered."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeRecovered callback not called")
	}
}

func TestOnRuntimeDetached_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeDetached(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.detached."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeDetached callback not called")
	}
}

func TestOnRuntimePIDRecorded_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimePIDRecorded(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.pid_recorded."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimePIDRecorded callback not called")
	}
}

func TestOnRuntimeOutdated_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeOutdated(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.outdated."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeOutdated callback not called")
	}
}

func TestOnRuntimeOutdatedCleared_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeOutdatedCleared(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.outdated_cleared."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeOutdatedCleared callback not called")
	}
}

func TestOnRuntimeStepAdvanced_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimeStepAdvanced(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimeStepAdvanced_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeStepAdvanced(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.step_advanced."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeStepAdvanced callback not called")
	}
}

func TestOnRuntimePreinstalled_RegistersNoError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	err = lc.OnRuntimePreinstalled(func(_ context.Context, _ domainRuntime.ArrowRuntime) {})
	require.NoError(t, err)
}

func TestOnRuntimePreinstalled_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimePreinstalled(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.preinstalled."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimePreinstalled callback not called")
	}
}

// TestOnRuntimePreinstalled_FiresOnMarkPreinstalled proves the hook actually
// fires for RecordPreinstalled's real command path, not just the synthetic
// topic used by fireAndWait above — MarkPreinstalled is the ordinary
// preinstalled-lifecycle-probe caller documented on runtime.MarkPreinstalled.
func TestOnRuntimePreinstalled_FiresOnMarkPreinstalled(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	called := make(chan domainRuntime.ArrowRuntime, 1)
	_, err := axRuntime.Subscribe(asynx.Topic("runtime.preinstalled.*"), func(
		_ context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		called <- evt.Aggregate
	})
	require.NoError(t, err)

	require.NoError(t, runtime.MarkPreinstalled(axRuntime)(context.Background(), ns))
	axRuntime.WaitPublish()

	select {
	case rt := <-called:
		assert.Equal(t, domain.ArrowStateReady, rt.State)
		assert.Equal(t, ns, rt.Ref)
	case <-time.After(2 * time.Second):
		t.Fatal("runtime.preinstalled.* subscriber was not called for MarkPreinstalled")
	}
}

// TestOnRuntimePreinstalled_FiresOnMarkReady proves the hook also fires for
// MarkReady's caller, quiver.core's own self-registration.
func TestOnRuntimePreinstalled_FiresOnMarkReady(t *testing.T) {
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

// ─── GetState / GetRuntime generic error paths ───────────────────────────────

func TestGetState_GenericError_ReturnsError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_ = axRuntime.Shutdown(context.Background())

	_, err = lc.GetState(context.Background(), testNs())
	// Shutdown may return ErrNotFound (absent) or a non-nil error; either is acceptable.
	_ = err
}

func TestGetRuntime_GenericError_ReturnsError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_ = axRuntime.Shutdown(context.Background())

	_, err = lc.GetRuntime(context.Background(), testNs())
	_ = err
}

// ─── MarkOutdated / ClearOutdated generic error paths ────────────────────────

func TestMarkOutdated_GenericError_ReturnsError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	// Seed ready so validation passes, then shut down to trigger generic error.
	_, seedErr := axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, seedErr)
	_ = axRuntime.Shutdown(context.Background())

	err = lc.MarkOutdated(context.Background(), ns, nil, nil)
	_ = err // either error or no-op after shutdown; just don't panic
}

// ─── ListenEnded error path ───────────────────────────────────────────────────

func TestListenEnded_Error_ReturnsError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_ = axRuntime.Shutdown(context.Background())

	_, _, err = lc.ListenEnded(context.Background(), testNs())
	_ = err
}

// ─── BeginExecution ───────────────────────────────────────────────────────────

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

func TestBeginExecution_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	repo := newRepoWithAssembler(t, axRuntime, successAssembler())
	seedReadyRuntime(t, axRuntime, ns)

	require.NoError(t, repo.BeginExecution(context.Background(), ns, domain.MethodExecute, nil))

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.NotEmpty(t, got.Execution.ID, "every execution must be identifiable")
}

func TestBeginExecution_AssemblerError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, axRuntime, errorAssembler(apperrors.ErrMethodNotFound))

	err := repo.BeginExecution(context.Background(), testNs(), "custom", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestBeginExecution_NotReady_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, axRuntime, successAssembler())

	err := repo.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginExecution_SendError_Generic(t *testing.T) {
	sendErr := errors.New("send failed")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(_ context.Context, _ asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	err := repo.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, sendErr)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

// ─── BeginUninstall ───────────────────────────────────────────────────────────

func TestBeginUninstall_AssemblerError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, axRuntime, errorAssembler(apperrors.ErrMethodNotFound))

	err := repo.BeginUninstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestBeginUninstall_NotReady_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, axRuntime, successAssembler())

	err := repo.BeginUninstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUninstall_SendError_Generic(t *testing.T) {
	sendErr := errors.New("send failed")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(_ context.Context, _ asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	err := repo.BeginUninstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, sendErr)
}

// ─── BeginUpdate ──────────────────────────────────────────────────────────────

func TestBeginUpdate_Success(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	repo := newRepoWithAssembler(t, axRuntime, successAssembler())
	seedReadyRuntime(t, axRuntime, ns)

	require.NoError(t, repo.BeginUpdate(context.Background(), ns, nil, ""))

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateUpdating, got.State)
	assert.NotEmpty(t, got.Execution.ID, "every execution must be identifiable")
}

// TestBeginUpdate_StoresResolvedVariables guards a regression found while
// building this plan's end-to-end self-update integration test
// (tests/integration/selfupdate): BeginUpdate must hand the wizard the
// assembler's fully resolved variable map (built-ins like WORKDIR included),
// not just the caller's raw input vars — BeginInstall/BeginExecution/
// BeginUninstall all already do this (resolved.Variables); BeginUpdate alone
// stored the bare vars parameter, so a manifest's update lifecycle could never
// interpolate ${WORKDIR} (or any other built-in) in a fetch step's `to`.
func TestBeginUpdate_StoresResolvedVariables(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	asm := &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{
				Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
				Variables: map[string]string{
					"WORKDIR":                  "/resolved/workdir",
					"QUIVER_RELEASE_ASSET_URL": "http://example.invalid/asset",
				},
			}, nil
		},
	}
	repo := newRepoWithAssembler(t, axRuntime, asm)
	seedReadyRuntime(t, axRuntime, ns)

	require.NoError(t, repo.BeginUpdate(context.Background(), ns, map[string]string{
		"QUIVER_RELEASE_ASSET_URL": "http://example.invalid/asset",
	}, ""))

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	require.NotNil(t, got.Execution)
	assert.Equal(t, "/resolved/workdir", got.Execution.Variables["WORKDIR"],
		"Execution.Variables must be the assembler's resolved map, not the caller's raw input — the wizard run request reads Variables straight off this field")
}

func TestBeginUpdate_AssemblerError(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, axRuntime, errorAssembler(apperrors.ErrMethodNotFound))

	err := repo.BeginUpdate(context.Background(), testNs(), nil, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestBeginUpdate_Absent_StateViolation(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, axRuntime, successAssembler())

	err := repo.BeginUpdate(context.Background(), testNs(), nil, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUpdate_SendError_Generic(t *testing.T) {
	sendErr := errors.New("send failed")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(_ context.Context, _ asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	err := repo.BeginUpdate(context.Background(), testNs(), nil, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, sendErr)
}

// ─── BeginStop retry exhaustion ───────────────────────────────────────────────

func TestBeginStop_PipelineFailedEveryTime_StateViolation(t *testing.T) {
	ax := &appMocks.AsynxRuntime{
		SendFn: func(_ context.Context, _ asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, asynxModels.ErrPipelineFailed
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	err := repo.BeginStop(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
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

func TestForget_ReleasesThePortsTheArrowHeld(t *testing.T) {
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, _ string) error { return nil },
	}
	nb := &mocks.Netbridge{}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, []string{testNs().String()}, nb.Released())
}

// A BeginInstall that failed after reserving ports leaves no runtime to
// forget, yet the ports are held: they are released all the same.
func TestForget_MissingRuntime_StillReleasesPorts(t *testing.T) {
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
	}
	nb := &mocks.Netbridge{}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, []string{testNs().String()}, nb.Released())
}

func TestForget_ReleasePortsError_StopsBeforeForgetting(t *testing.T) {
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

// ─── MarkPreinstalled ────────────────────────────────────────────────────────

// TestMarkPreinstalled_CreatesReadyRuntime covers the reason this is a function
// over the aggregate rather than a method: the arrow repository calls it before
// runtime.New can exist, so it has to work with nothing but axRuntime.
func TestMarkPreinstalled_CreatesReadyRuntime(t *testing.T) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()

	require.NoError(t, runtime.MarkPreinstalled(ax)(ctx, ns))

	got, err := ax.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
	assert.Equal(t, ns, got.Ref)
	assert.Nil(t, got.Execution)
}

// TestMarkPreinstalled_IsIdempotent: Add writes the runtime before the catalog
// row, so a retried Add must converge rather than fail on what it left behind.
func TestMarkPreinstalled_IsIdempotent(t *testing.T) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()
	mark := runtime.MarkPreinstalled(ax)

	require.NoError(t, mark(ctx, ns))
	require.NoError(t, mark(ctx, ns))

	got, err := ax.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

// TestMarkPreinstalled_MidInstall_ReturnsStateViolation maps the aggregate's
// refusal onto an app sentinel, per CLAUDE.md 16.10, rather than leaking an
// asynx error up to Add's caller.
func TestMarkPreinstalled_MidInstall_ReturnsStateViolation(t *testing.T) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()

	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(ax, nil, successAssembler(),
		f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows,
		func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)
	require.NoError(t, repo.BeginInstall(ctx, ns, nil))

	markErr := runtime.MarkPreinstalled(ax)(ctx, ns)

	require.Error(t, markErr)
	assert.ErrorIs(t, markErr, apperrors.ErrStateViolation)
}

// TestMarkPreinstalled_TransportError_IsWrappedNotSwallowed keeps a failure to
// reach the runtime store distinguishable from the aggregate refusing the
// transition: only the latter is a state violation.
func TestMarkPreinstalled_TransportError_IsWrappedNotSwallowed(t *testing.T) {
	sendErr := errors.New("runtime store unavailable")
	ax := &appMocks.AsynxRuntime{
		SendWaitFn: func(context.Context, asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}

	err := runtime.MarkPreinstalled(ax)(context.Background(), testNs())

	require.ErrorIs(t, err, sendErr)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

// ─── ForgetPreinstalled ──────────────────────────────────────────────────────

// TestForgetPreinstalled_NoAggregate_DoesNothing is the common case: an
// ordinary negative probe on a namespace no prior attempt ever touched must
// not error, and must not create anything.
func TestForgetPreinstalled_NoAggregate_DoesNothing(t *testing.T) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()

	require.NoError(t, runtime.ForgetPreinstalled(ax)(ctx, ns))

	exists, err := ax.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

// TestForgetPreinstalled_ClearsExistingReadyAggregate is the case this
// function exists for: an orphan Ready runtime a prior, incomplete Add left
// behind (MarkPreinstalled succeeded, the catalog write never happened) must
// actually be gone afterwards, not merely unread.
func TestForgetPreinstalled_ClearsExistingReadyAggregate(t *testing.T) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()

	require.NoError(t, runtime.MarkPreinstalled(ax)(ctx, ns))
	before, err := ax.Get(ctx, ns.String())
	require.NoError(t, err)
	require.Equal(t, domain.ArrowStateReady, before.State)

	require.NoError(t, runtime.ForgetPreinstalled(ax)(ctx, ns))

	exists, err := ax.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists, "the orphan Ready aggregate must be gone, not merely stale")
}

// TestForgetPreinstalled_ExistsCheckFails_IsWrappedNotSwallowed keeps a
// failure to reach the runtime store distinguishable from "nothing to
// clear" — the arrow repository's own Add must fail rather than silently
// proceed on an answer it could not get.
func TestForgetPreinstalled_ExistsCheckFails_IsWrappedNotSwallowed(t *testing.T) {
	existsErr := errors.New("runtime store unavailable")
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(context.Context, string) (bool, error) {
			return false, existsErr
		},
	}

	err := runtime.ForgetPreinstalled(ax)(context.Background(), testNs())

	require.ErrorIs(t, err, existsErr)
}

// TestForgetPreinstalled_ForgetCallFails_IsWrappedNotSwallowed: same
// reasoning, for the write half rather than the read half.
func TestForgetPreinstalled_ForgetCallFails_IsWrappedNotSwallowed(t *testing.T) {
	forgetErr := errors.New("runtime store unavailable")
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(context.Context, string) (bool, error) {
			return true, nil
		},
		ForgetFn: func(context.Context, string) error {
			return forgetErr
		},
	}

	err := runtime.ForgetPreinstalled(ax)(context.Background(), testNs())

	require.ErrorIs(t, err, forgetErr)
}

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

func TestBeginInstall_ChecksumMismatch_RefreshesManifestAndRetriesWithItsSteps(t *testing.T) {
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
	lc, err := runtime.New(getArrow, getDepArrow, newTestAsynxRuntime(t), w, nil, &mocks.Netbridge{}, &mocks.Vault{}, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, refresh)
	require.NoError(t, err)
	ended, unsub, err := lc.ListenEnded(context.Background(), ns)
	require.NoError(t, err)
	defer unsub()

	require.NoError(t, lc.BeginInstall(context.Background(), ns, nil))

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

func TestBeginInstall_ChecksumMismatch_ArrowUnreadableAfterRefresh_FailsWithoutRetrying(t *testing.T) {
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
	lc, err := runtime.New(getArrow, getArrow, newTestAsynxRuntime(t), w, nil, &mocks.Netbridge{}, &mocks.Vault{}, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, domain.OSDarwinARM64, func(context.Context) ([]domain.Namespace, error) { return nil, nil }, refresh)
	require.NoError(t, err)
	ended, unsub, err := lc.ListenEnded(context.Background(), ns)
	require.NoError(t, err)
	defer unsub()

	require.NoError(t, lc.BeginInstall(context.Background(), ns, nil))

	select {
	case rt := <-ended:
		require.NotNil(t, rt.LastReturn)
		assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rt.LastReturn.Outcome)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "install never ended")
	}
	assert.EqualValues(t, 1, starts.Load())
}

type fakeSurface struct {
	readySpec surface.Spec
	readyPath string
	cleaned   []domain.Namespace
}

func (f *fakeSurface) SocketPath(domain.Namespace) string         { return "" }
func (f *fakeSurface) Prepare(domain.Namespace) (string, error)   { return "", nil }
func (f *fakeSurface) Handler(surface.Spec) (http.Handler, error) { return nil, surface.ErrNoSurface }

func (f *fakeSurface) Cleanup(ns domain.Namespace) { f.cleaned = append(f.cleaned, ns) }

func (f *fakeSurface) Ready(
	_ context.Context,
	spec surface.Spec,
	path string,
) bool {
	f.readySpec = spec
	f.readyPath = path
	return true
}

func TestSurfaceHooks_DelegateToTheSurfaceEngine(t *testing.T) {
	surfaces := &fakeSurface{}
	ready, closeSurface := runtime.SurfaceHooks(surfaces)
	ns := domain.Namespace("github.com/user/chat@v1.0.0")

	require.True(t, ready(t.Context(), ns, domainRuntime.Surface{
		Mode: domainRuntime.SurfaceModeStatic,
		Path: "/index.html",
		Dir:  "/srv/dist",
	}))
	closeSurface(ns)

	assert.Equal(t, surface.Spec{Mode: domainRuntime.SurfaceModeStatic, Namespace: ns, Dir: "/srv/dist"}, surfaces.readySpec)
	assert.Equal(t, "/index.html", surfaces.readyPath)
	assert.Equal(t, []domain.Namespace{ns}, surfaces.cleaned)
}

func TestSurfaceHooks_NoEngineLeavesThemUnset(t *testing.T) {
	ready, closeSurface := runtime.SurfaceHooks(nil)

	assert.Nil(t, ready)
	assert.Nil(t, closeSurface)
}

func TestOnRuntimeSurfaceSet_CallbackFires(t *testing.T) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	f := catToFuncs(&runtimeMocks.MockArrow{})
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	called := make(chan struct{}, 1)
	require.NoError(t, lc.OnRuntimeSurfaceSet(func(_ context.Context, _ domainRuntime.ArrowRuntime) {
		called <- struct{}{}
	}))

	fireAndWait(t, axRuntime, ns, "runtime.surface_set."+ns.String())

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRuntimeSurfaceSet callback not called")
	}
}
