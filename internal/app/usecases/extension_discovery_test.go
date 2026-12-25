package usecases

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
)

const extendedArrow = "github.com/char2cs/crowbar"

func TestDiscovery_StartExtensions_RunsThePassForOneArrow(
	t *testing.T,
) {
	query := discovery.ExtensionQuery{Text: " jira ", Parent: extendedArrow, Type: "theme"}
	asked := make(chan discovery.ExtensionQuery, 1)
	uc := NewDiscoveryUsecase(&stubPipeline{extensions: func(_ context.Context, q discovery.ExtensionQuery) (discovery.Outcome, error) {
		asked <- q
		return discovery.Outcome{Found: 3, Verified: 1, Skipped: 2}, nil
	}})

	started, err := uc.StartExtensions(t.Context(), query)
	require.NoError(t, err)
	<-uc.Done(started.ID)
	finished, err := uc.Get(t.Context(), started.ID)

	require.NoError(t, err)
	assert.Equal(t, query, <-asked)
	assert.Equal(t, "jira", started.Query)
	assert.Equal(t, JobRunning, started.Status)
	assert.Equal(t, JobCompleted, finished.Status)
	assert.Equal(t, discovery.Outcome{Found: 3, Verified: 1, Skipped: 2}, finished.Outcome)
}

func TestDiscovery_StartExtensions_Refused(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		query discovery.ExtensionQuery
		want  error
	}{
		{name: "no words", query: discovery.ExtensionQuery{Parent: extendedArrow}, want: apperrors.ErrSearchWordsRequired},
		{name: "no namespace", query: discovery.ExtensionQuery{Text: "jira", Parent: "crowbar"}, want: apperrors.ErrInvalidNamespace},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			job, err := NewDiscoveryUsecase(&stubPipeline{}).StartExtensions(t.Context(), tc.query)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, Job{}, job)
		})
	}
}

func TestDiscovery_StartExtensions_WithoutAPipeline(
	t *testing.T,
) {
	_, err := NewDiscoveryUsecase(nil).StartExtensions(t.Context(), discovery.ExtensionQuery{Text: "jira", Parent: extendedArrow})

	require.ErrorContains(t, err, "discovery is not configured")
}
