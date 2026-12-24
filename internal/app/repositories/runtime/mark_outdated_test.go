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

func TestMarkOutdated_ReadyState_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, err)

	err = lc.MarkOutdated(context.Background(), ns, nil, nil)
	require.NoError(t, err)

	state, err := lc.GetState(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateOutdated, state)
}

func TestMarkOutdated_NotReadyState_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	cat := &runtimeMocks.MockArrow{}
	ns := testNs()

	f := catToFuncs(cat)
	lc, err := runtime.NewTestable(axRuntime, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	_, err = axRuntime.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateInstalling})
	require.NoError(t, err)

	err = lc.MarkOutdated(context.Background(), ns, nil, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestMarkOutdated_GenericError_ReturnsError(
	t *testing.T,
) {
	sendErr := errors.New("event store down")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(
			context.Context,
			asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.ErrorIs(t, repo.MarkOutdated(context.Background(), testNs(), nil, nil), sendErr)
}
