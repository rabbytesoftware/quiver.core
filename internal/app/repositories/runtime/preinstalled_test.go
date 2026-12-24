package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestMarkPreinstalled_FiresOnRuntimePreinstalled(
	t *testing.T,
) {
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

	rt := <-called
	assert.Equal(t, domain.ArrowStateReady, rt.State)
	assert.Equal(t, ns, rt.Ref)
}

func TestMarkPreinstalled_CreatesReadyRuntime(
	t *testing.T,
) {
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

func TestMarkPreinstalled_IsIdempotent(
	t *testing.T,
) {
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

func TestMarkPreinstalled_MidInstall_ReturnsStateViolation(
	t *testing.T,
) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()

	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(ax, nil, successAssembler(),
		f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows,
		func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)
	require.NoError(t, repo.BeginInstall(ctx, installOrder(ns)))

	markErr := runtime.MarkPreinstalled(ax)(ctx, ns)

	require.Error(t, markErr)
	assert.ErrorIs(t, markErr, apperrors.ErrStateViolation)
}

func TestMarkPreinstalled_TransportError_IsWrappedNotSwallowed(
	t *testing.T,
) {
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

func TestForgetPreinstalled_NoAggregate_DoesNothing(
	t *testing.T,
) {
	ctx := context.Background()
	ax := newTestAsynxRuntime(t)
	ns := testNs()

	require.NoError(t, runtime.ForgetPreinstalled(ax)(ctx, ns))

	exists, err := ax.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestForgetPreinstalled_ClearsExistingReadyAggregate(
	t *testing.T,
) {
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

func TestForgetPreinstalled_ExistsCheckFails_IsWrappedNotSwallowed(
	t *testing.T,
) {
	existsErr := errors.New("runtime store unavailable")
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(context.Context, string) (bool, error) {
			return false, existsErr
		},
	}

	err := runtime.ForgetPreinstalled(ax)(context.Background(), testNs())

	require.ErrorIs(t, err, existsErr)
}

func TestForgetPreinstalled_ForgetCallFails_IsWrappedNotSwallowed(
	t *testing.T,
) {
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
