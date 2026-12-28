package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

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
