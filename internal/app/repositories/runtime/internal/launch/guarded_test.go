package launch_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func guardedOrders(
	ctx context.Context,
	l launch.Launch,
) map[string]error {
	return map[string]error{
		"install":   l.BeginInstall(ctx, testNs(), nil),
		"update":    l.BeginUpdate(ctx, testNs(), nil, "v2"),
		"uninstall": l.BeginUninstall(ctx, testNs(), nil),
		"start":     l.BeginExecution(ctx, testNs(), domain.MethodExecute, nil),
	}
}

func TestGuarded_NothingBeginsWhileWhatTheLastRunLeftStillRuns(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	inner := launch.New(ax, successAssembler(), absent)
	refusing := launch.Guarded(inner, func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		return apperrors.NewProgramLeft(ns, 5000)
	})

	for name, err := range guardedOrders(t.Context(), refusing) {
		require.ErrorIs(t, err, apperrors.ErrProgramLeft, name)
	}
	exists, err := ax.Exists(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestGuarded_NothingWasLeft_ReachesTheLaunch(
	t *testing.T,
) {
	asked := launch.New(newTestAsynxRuntime(t), errorAssembler(assert.AnError), absent)
	free := launch.Guarded(asked, noError)

	for name, err := range guardedOrders(t.Context(), free) {
		require.Error(t, err, name)
		require.NotErrorIs(t, err, apperrors.ErrProgramLeft, name)
	}
}

func noError(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func TestGuarded_AProgramThatIsRecordedAfterTheCheck_IsKept(
	t *testing.T,
) {
	living := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 43, Birth: "1"}}}
	orders := map[string]struct {
		state domain.ArrowState
		begin func(
			l launch.Launch,
		) error
	}{
		"install":   {domain.ArrowStateAbsent, func(l launch.Launch) error { return l.BeginInstall(t.Context(), testNs(), nil) }},
		"update":    {domain.ArrowStateReady, func(l launch.Launch) error { return l.BeginUpdate(t.Context(), testNs(), nil, "v2") }},
		"uninstall": {domain.ArrowStateReady, func(l launch.Launch) error { return l.BeginUninstall(t.Context(), testNs(), nil) }},
		"start":     {domain.ArrowStateReady, func(l launch.Launch) error { return l.BeginExecution(t.Context(), testNs(), domain.MethodExecute, nil) }},
	}
	for name, tc := range orders {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.SendWait(t.Context(), setRuntimeStateCmd{ns: testNs(), state: tc.state})
			require.NoError(t, err)
			late := launch.Guarded(launch.New(ax, successAssembler(), absent), recordingUnended(ax, living))

			require.NoError(t, tc.begin(late))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.NotNil(t, got.Execution)
			assert.Equal(t, domainRuntime.Processes{living}, got.Unended)
		})
	}
}

func recordingUnended(
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	living domainRuntime.Process,
) func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return func(
		ctx context.Context,
		ns domain.Namespace,
	) error {
		_, err := ax.SendWait(ctx, commands.RecordUnended{Namespace: ns, Process: living})
		return err
	}
}
