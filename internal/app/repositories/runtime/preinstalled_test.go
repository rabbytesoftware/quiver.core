package runtime_test

import (
	"context"
	"errors"
	"testing"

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
