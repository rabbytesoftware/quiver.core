package runtimeinternal_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func newTestAsynxRuntimeForReactions(t *testing.T) asynx.Asynx[domainRuntime.ArrowRuntime] {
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

func hooksInstallingWith(
	markInstalled func(context.Context, domain.Namespace, time.Time) error,
) runtimeinternal.CatalogHooks {
	return runtimeinternal.CatalogHooks{
		MarkInstalled:   markInstalled,
		MarkUninstalled: noopMarkUninstalled,
		MarkLastUsed:    noopMarkLastUsed,
		FollowPorts:     func(context.Context, domain.Namespace) {},
		StateChanged:    func(domain.Namespace) {},
	}
}

func TestRegisterReactions_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	w := &mocks.Wizard{}
	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(noopMarkInstalled), w, noopDrain())
	require.NoError(t, err)
}

func TestRegisterReactions_NilWizard_DoesNotPanic(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(noopMarkInstalled), nil, noopDrain())
	require.NoError(t, err)
}

func TestOnBegun_NilExecution_NoOp(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	w := &mocks.Wizard{}
	called := atomic.Bool{}
	markInstalled := func(ctx context.Context, ns domain.Namespace, at time.Time) error {
		called.Store(true)
		return nil
	}

	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(markInstalled), w, noopDrain())
	require.NoError(t, err)

	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	_, err = axRuntime.Send(context.Background(), beginExecCmdWithNilExec{ns: ns})
	require.NoError(t, err)
	axRuntime.WaitPublish()

	assert.False(t, called.Load())
}

func TestOnBegun_NilWizard_NoOp(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	called := atomic.Bool{}
	markInstalled := func(ctx context.Context, ns domain.Namespace, at time.Time) error {
		called.Store(true)
		return nil
	}

	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(markInstalled), nil, noopDrain())
	require.NoError(t, err)

	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	_, err = axRuntime.Send(context.Background(), commands.BeginInstall{
		Namespace: ns,
		Steps:     domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
	})
	require.NoError(t, err)
	axRuntime.WaitPublish()

	assert.False(t, called.Load())
}

func TestOnBegun_WithWizard_ExecutesAndDrains(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	installed := make(chan domain.Namespace, 1)
	markInstalled := func(ctx context.Context, ns domain.Namespace, at time.Time) error {
		installed <- ns
		return nil
	}

	w := &mocks.Wizard{}
	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(markInstalled), w, noopDrain())
	require.NoError(t, err)

	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	_, err = axRuntime.Send(context.Background(), commands.BeginInstall{
		Namespace: ns,
		Steps:     domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
	})
	require.NoError(t, err)

	assert.Equal(t, ns, <-installed)
}

func TestRegisterReactions_ShutdownAsynx_Error(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	_ = axRuntime.Shutdown(context.Background())

	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(noopMarkInstalled), nil, noopDrain())
	require.Error(t, err)
}

func noopDrain() func(method string) (func(), bool) {
	return func(_ string) (func(), bool) {
		return func() {}, true
	}
}

// ─── Seeding helpers ─────────────────────────────────────────────────────────

// beginExecCmdWithNilExec forces an event where the runtime.Execution is nil
// to test the onBegun nil-guard branch. We bypass the normal BeginExecution cmd
// by directly emitting a "begun" event with no execution.
type beginExecCmdWithNilExec struct {
	ns domain.Namespace
}

func (c beginExecCmdWithNilExec) AggregateID() string  { return c.ns.String() }
func (c beginExecCmdWithNilExec) EventName() string    { return "runtime.begun." + c.ns.String() }
func (c beginExecCmdWithNilExec) ShouldSnapshot() bool { return true }
func (c beginExecCmdWithNilExec) Validate(current *domainRuntime.ArrowRuntime) error {
	return nil
}

func (c beginExecCmdWithNilExec) EmitEvent(_ *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       c.ns,
		State:     domain.ArrowStateRunning,
		Execution: nil, // explicitly nil
	}
}

func TestOnBegun_DrainGateClosed_DoesNotDrain(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntimeForReactions(t)
	markInstalledCalled := atomic.Bool{}
	markInstalled := func(ctx context.Context, ns domain.Namespace, at time.Time) error {
		markInstalledCalled.Store(true)
		return nil
	}

	closedGate := func(_ string) (func(), bool) { return nil, false }
	err := runtimeinternal.RegisterReactions(axRuntime, hooksInstallingWith(markInstalled), &mocks.Wizard{}, closedGate)
	require.NoError(t, err)

	ns := domain.Namespace("github.com/user/gate-closed@v1.0.0")
	_, err = axRuntime.Send(context.Background(), commands.BeginInstall{
		Namespace: ns,
		Steps:     domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
	})
	require.NoError(t, err)
	axRuntime.WaitPublish()

	assert.False(t, markInstalledCalled.Load(), "a closed drain gate must not start a drain")
}
