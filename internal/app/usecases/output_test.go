package usecases_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func outputOf(
	arrow *ucmocks.MockArrow,
	rt *ucmocks.MockRuntime,
) usecases.OutputUsecase {
<<<<<<< HEAD
	runtimes := usecases.NewRuntimeUsecase(arrow, rt, lifecycle.New(arrow, rt, &ucmocks.MockGraph{}, nil, nil, &ucmocks.MockDownloadQueue{}, "", nil))
=======
	lc, _ := lifecycle.New(arrow, rt, &ucmocks.MockGraph{}, &ucmocks.MockDownloadQueue{}, arrow, &ucmocks.MockRuntimeNames{}, "")
	runtimes := usecases.NewRuntimeUsecase(arrow, rt, lc)
>>>>>>> 0bde1c23
	return usecases.NewOutputUsecase(runtimes, rt)
}

func TestOutput_AsksForTheCataloguedVersion(
	t *testing.T,
) {
	const row = domain.Namespace("github.com/user/repo@stable")
	arrow := &ucmocks.MockArrow{
		ResolveCataloguedFn: func(
			context.Context,
			domain.Namespace,
		) (domain.Namespace, error) {
			return row, nil
		},
		ExistsFn: func(
			context.Context,
			domain.Namespace,
		) (bool, error) {
			return true, nil
		},
	}
	rt := &ucmocks.MockRuntime{MockRunning: ucmocks.MockRunning{
		ReadOutputFn: func(
			_ context.Context,
			ns domain.Namespace,
			method string,
			lines int,
		) (models.Output, error) {
			return models.Output{Method: method, ExecutionID: ns.String(), Truncated: lines == 7}, nil
		},
		FollowOutputFn: func(
			_ context.Context,
			ns domain.Namespace,
			method string,
			lines int,
		) (models.OutputFeed, error) {
			require.Equal(t, 7, lines)
			return models.OutputFeed{Method: method, ExecutionID: ns.String()}, nil
		},
	}}
	uc := outputOf(arrow, rt)

	read, err := uc.Read(t.Context(), row.BareNamespace(), "backup", 7)
	require.NoError(t, err)
	feed, err := uc.Follow(t.Context(), row.BareNamespace(), "backup", 7)
	require.NoError(t, err)

	assert.Equal(t, models.Output{Method: "backup", ExecutionID: row.String(), Truncated: true}, read)
	assert.Equal(t, models.OutputFeed{Method: "backup", ExecutionID: row.String()}, feed)
}

func TestOutput_UnknownArrow_IsNotFound(
	t *testing.T,
) {
	uc := outputOf(&ucmocks.MockArrow{}, &ucmocks.MockRuntime{})

	_, read := uc.Read(t.Context(), "github.com/user/none", "_execute", 1)
	_, follow := uc.Follow(t.Context(), "github.com/user/none", "_execute", 1)

	require.ErrorIs(t, read, apperrors.ErrNotFound)
	require.ErrorIs(t, follow, apperrors.ErrNotFound)
}
