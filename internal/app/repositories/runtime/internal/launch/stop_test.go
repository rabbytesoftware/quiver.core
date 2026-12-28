package launch_test

import (
	"context"
	"errors"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestBeginStop_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	seedRunningRuntime(t, axRuntime, ns)

	err := repo.BeginStop(context.Background(), ns)
	require.NoError(t, err)
}

func TestBeginStop_NotRunning_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginStop_StateViolation_ReturnsErrStateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginStop_SendError_Generic(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	seedRunningRuntime(t, axRuntime, ns)
	_ = axRuntime.Shutdown(context.Background())

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginStop_AssemblerMethodNotFound_FallsBackToEmptySteps(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	notFoundAsm := &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{}, apperrors.ErrMethodNotFound
		},
	}

	repo := launch.New(axRuntime, notFoundAsm, absent)

	seedRunningRuntime(t, axRuntime, ns)

	err := repo.BeginStop(context.Background(), ns)
	require.NoError(t, err)
}

func TestBeginStop_AssemblerGenericError_ReturnsError(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	errAsm := &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{}, errors.New("assembler internal error")
		},
	}

	repo := launch.New(axRuntime, errAsm, absent)

	seedRunningRuntime(t, axRuntime, ns)

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginStop_PipelineFailedEveryTime_StateViolation(
	t *testing.T,
) {
	ax := &appMocks.AsynxRuntime{
		SendFn: func(_ context.Context, _ asynxModels.Command[domainRuntime.ArrowRuntime]) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, asynxModels.ErrPipelineFailed
		},
	}
	repo := launch.New(ax, successAssembler(), absent)

	err := repo.BeginStop(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}
