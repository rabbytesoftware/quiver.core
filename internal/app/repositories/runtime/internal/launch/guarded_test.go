package launch_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func guardedOrders(
	ctx context.Context,
	l launch.Launch,
) map[string]error {
	return map[string]error{
		"prepare":   l.Prepare(ctx, installOrder(testNs())),
		"install":   l.BeginInstall(ctx, installOrder(testNs())),
		"update":    l.BeginUpdate(ctx, updateOrder(testNs(), "v2")),
		"uninstall": l.BeginUninstall(ctx, testNs(), nil),
		"start":     l.BeginExecution(ctx, testNs(), domain.MethodExecute, nil),
		"service":   l.BeginService(ctx, testNs()),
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
	free := launch.Guarded(asked, func(
		context.Context,
		domain.Namespace,
	) error {
		return nil
	})

	for name, err := range guardedOrders(t.Context(), free) {
		require.Error(t, err, name)
		require.NotErrorIs(t, err, apperrors.ErrProgramLeft, name)
	}
}
