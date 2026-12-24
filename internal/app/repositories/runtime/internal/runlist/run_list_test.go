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
		"d/idle@v1":     {State: domain.ArrowStateReady, LastReturn: &domainRuntime.Return{JobID: "job-1"}},
		"e/gone@v1":     nil,
		"g/library@v1":  {State: domain.ArrowStateInstalling, Execution: &domainRuntime.Execution{JobID: "job-1"}},
		"h/app@v1":      {State: domain.ArrowStateUpdating, Execution: &domainRuntime.Execution{JobID: "job-1"}},
		"i/other@v1":    {State: domain.ArrowStateInstalling, Execution: &domainRuntime.Execution{JobID: "job-2"}},
	}
	list := func(
		context.Context,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{
			"a/service@v1", "b/stopping@v1", "c/person@v1", "d/idle@v1", "e/gone@v1",
			"f/other@v1", "g/library@v1", "h/app@v1", "i/other@v1",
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

func TestJobRuns_AreTheOnesOfThatJobAlone(
	t *testing.T,
) {
	testCases := map[string][]domain.Namespace{
		"job-1": {"g/library@v1", "h/app@v1"},
		"job-2": {"i/other@v1"},
		"job-3": {},
	}
	for jobID, want := range testCases {
		t.Run(jobID, func(
			t *testing.T,
		) {
			living, unread, err := fakeRuns("").JobRuns(t.Context(), jobID)

			require.NoError(t, err)
			assert.Equal(t, want, living)
			assert.Empty(t, unread)
		})
	}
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
	_, _, jobErr := unreadable.JobRuns(t.Context(), "job-1")

	require.ErrorIs(t, serviceErr, assert.AnError)
	require.ErrorIs(t, jobErr, assert.AnError)
}

func TestJobRuns_ARowThatCannotBeRead_IsNamed(
	t *testing.T,
) {
	living, unread, err := fakeRuns("f/other@v1").JobRuns(t.Context(), "job-1")

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"g/library@v1", "h/app@v1"}, living)
	assert.Equal(t, []domain.Namespace{"f/other@v1"}, unread)
}
