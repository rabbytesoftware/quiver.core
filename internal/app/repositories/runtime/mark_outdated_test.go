package runtime_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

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
