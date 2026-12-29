package runtime_test

import (
	"context"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func listing(
	t *testing.T,
	rows map[string]domainRuntime.ArrowRuntime,
	known []domain.Namespace,
	listErr error,
) runtime.Runtime {
	t.Helper()
	ax := &appMocks.AsynxRuntime{GetFn: func(_ context.Context, id string) (domainRuntime.ArrowRuntime, error) {
		if id == "f/unreadable@v1" {
			return domainRuntime.ArrowRuntime{}, assert.AnError
		}
		row, isKnown := rows[id]
		if !isKnown {
			return row, asynxModels.ErrNotFound
		}
		return row, nil
	}}
	repo, err := runtime.NewTestable(ax, nil, successAssembler(), nil, nil, nil, nil, nil, func(context.Context) ([]domain.Namespace, error) {
		return known, listErr
	})
	require.NoError(t, err)
	return repo
}

func TestServiceRuns_AreTheOnesThatRunForAnotherArrow(
	t *testing.T,
) {
	service := &domainRuntime.Execution{Method: domain.MethodExecute, Service: true}
	repo := listing(t, map[string]domainRuntime.ArrowRuntime{
		"a/service@v1":  {State: domain.ArrowStateRunning, Execution: service},
		"b/stopping@v1": {State: domain.ArrowStateStopping, Execution: service},
		"c/person@v1":   {State: domain.ArrowStateRunning, Execution: &domainRuntime.Execution{Method: domain.MethodExecute}},
		"d/idle@v1":     {State: domain.ArrowStateReady},
	}, []domain.Namespace{"a/service@v1", "b/stopping@v1", "c/person@v1", "d/idle@v1", "e/gone@v1", "f/unreadable@v1"}, nil)

	runs, err := repo.ServiceRuns(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"a/service@v1"}, runs)
}

func TestServiceRuns_AnUnreadableListIsAnError(
	t *testing.T,
) {
	_, err := listing(t, nil, nil, assert.AnError).ServiceRuns(t.Context())

	require.ErrorIs(t, err, assert.AnError)
}
