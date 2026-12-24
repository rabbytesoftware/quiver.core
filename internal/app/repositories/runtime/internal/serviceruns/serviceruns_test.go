package serviceruns_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/serviceruns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestServiceRuns(
	t *testing.T,
) {
	service := &domainRuntime.Execution{Method: domain.MethodExecute, Service: true}
	known := map[domain.Namespace]*domainRuntime.ArrowRuntime{
		"a/service@v1":  {State: domain.ArrowStateRunning, Execution: service},
		"b/stopping@v1": {State: domain.ArrowStateStopping, Execution: service},
		"c/person@v1":   {State: domain.ArrowStateRunning, Execution: &domainRuntime.Execution{Method: domain.MethodExecute}},
		"d/idle@v1":     {State: domain.ArrowStateReady},
		"e/gone@v1":     nil,
	}

	runs, err := serviceruns.ServiceRuns(
		t.Context(),
		func(context.Context) ([]domain.Namespace, error) {
			return []domain.Namespace{"a/service@v1", "b/stopping@v1", "c/person@v1", "d/idle@v1", "e/gone@v1", "f/unreadable@v1"}, nil
		},
		func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns == "f/unreadable@v1" {
				return nil, errors.New("disk")
			}
			return known[ns], nil
		},
	)

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"a/service@v1"}, runs)
}

func TestServiceRuns_UnreadableList(
	t *testing.T,
) {
	unreadable := errors.New("disk")

	_, err := serviceruns.ServiceRuns(
		t.Context(),
		func(context.Context) ([]domain.Namespace, error) { return nil, unreadable },
		nil,
	)

	require.ErrorIs(t, err, unreadable)
}
