package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestMockLifecycleSwitch_AnswersWhatItIsGiven(
	t *testing.T,
) {
	quiet := &mocks.MockLifecycleSwitch{}
	failing := &mocks.MockLifecycleSwitch{SwitchFn: func(context.Context, domain.Namespace, string, map[string]string) (downloadjob.Job, bool, error) {
		return downloadjob.Job{}, false, assert.AnError
	}}

	_, queued, err := quiet.Switch(t.Context(), "github.com/u/r@stable", "nightly", nil)
	require.NoError(t, err)
	assert.False(t, queued)
	_, _, err = failing.Switch(t.Context(), "github.com/u/r@stable", "nightly", nil)
	require.ErrorIs(t, err, assert.AnError)

	quiet.GoOnWithJobs(t.Context())
	leave, err := quiet.EnterName("add", "github.com/u/r@stable")
	require.NoError(t, err)
	leave()
	leave, err = quiet.UseName("stop", "github.com/u/r@stable")
	require.NoError(t, err)
	leave()
	leave, err = quiet.EnterNeeds("add", &domain.Arrow{})
	require.NoError(t, err)
	leave()

	_, isSwitching, err := quiet.RefreshSwitch(t.Context(), "github.com/u/r@stable")
	require.NoError(t, err)
	assert.False(t, isSwitching)
	require.NoError(t, quiet.CancelJob(t.Context(), "a"))
	quiet.CancelJobFn = func(context.Context, string) error { return assert.AnError }
	assert.ErrorIs(t, quiet.CancelJob(t.Context(), "a"), assert.AnError)
}
