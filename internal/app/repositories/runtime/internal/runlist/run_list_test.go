package runlist_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/runlist"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func fakeRuns(
	unreadable domain.Namespace,
) runlist.RunList {
	service := &domainRuntime.Execution{Method: domain.MethodExecute, Service: true}
	known := map[domain.Namespace]*domainRuntime.ArrowRuntime{
		"a/service@v1":  {State: domain.ArrowStateRunning, Execution: service},
		"b/stopping@v1": {State: domain.ArrowStateStopping, Execution: service},
		"c/person@v1":   {State: domain.ArrowStateRunning, Execution: &domainRuntime.Execution{Method: domain.MethodExecute}},
		"d/idle@v1":     {State: domain.ArrowStateReady},
		"e/gone@v1":     nil,
	}
	list := func(
		context.Context,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{
			"a/service@v1", "b/stopping@v1", "c/person@v1", "d/idle@v1", "e/gone@v1",
			"f/other@v1",
		}, nil
	}
	return runlist.New(list, func(
		_ context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		if ns == unreadable {
			return nil, assert.AnError
		}
		return known[ns], nil
	})
}

func TestServiceRuns_AreTheOnesThatRunForAnotherArrow(
	t *testing.T,
) {
	runs, err := fakeRuns("f/other@v1").ServiceRuns(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"a/service@v1"}, runs)
}

func TestRuns_AnUnreadableListIsAnError(
	t *testing.T,
) {
	unreadable := runlist.New(func(
		context.Context,
	) ([]domain.Namespace, error) {
		return nil, assert.AnError
	}, nil)

	_, serviceErr := unreadable.ServiceRuns(t.Context())

	require.ErrorIs(t, serviceErr, assert.AnError)
}
