package usecases

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func cancelling(
	queue *ucmocks.MockDownloadQueue,
) *ucmocks.MockLifecycle {
	return &ucmocks.MockLifecycle{MockLifecycleJobs: ucmocks.MockLifecycleJobs{CancelJobFn: queue.Cancel}}
}

func TestDownloadUsecase_EveryCallReachesTheQueue(
	t *testing.T,
) {
	queue := &ucmocks.MockDownloadQueue{Current: downloadjob.Queue{Paused: true}}
	uc := NewDownloadUsecase(queue, cancelling(queue))

	current, err := uc.Queue(t.Context())
	require.NoError(t, err)
	require.NoError(t, uc.Pause(t.Context(), "a"))
	require.NoError(t, uc.Resume(t.Context(), "a"))
	require.NoError(t, uc.Move(t.Context(), "b", 2))
	require.NoError(t, uc.Cancel(t.Context(), "b"))
	require.NoError(t, uc.ClearFinished(t.Context()))

	assert.Equal(t, downloadjob.Queue{Paused: true}, current)
	assert.Equal(t, []string{"pause a", "resume a", "move b 2", "cancel b", "clear finished"}, queue.Calls)
}

func TestDownloadUsecase_ARefusalSaysWhatWasTried(
	t *testing.T,
) {
	queue := &ucmocks.MockDownloadQueue{Err: assert.AnError}
	uc := NewDownloadUsecase(queue, cancelling(queue))
	read := func() error {
		_, err := uc.Queue(t.Context())
		return err
	}
	testCases := []struct {
		name string
		call func() error
		want string
	}{
		{"read", read, "read downloads: "},
		{"pause", func() error { return uc.Pause(t.Context(), "a") }, "pause download: "},
		{"resume", func() error { return uc.Resume(t.Context(), "a") }, "resume download: "},
		{"move", func() error { return uc.Move(t.Context(), "a", 0) }, "move download: "},
		{"cancel", func() error { return uc.Cancel(t.Context(), "a") }, "cancel download: "},
		{"clear", func() error { return uc.ClearFinished(t.Context()) }, "clear finished downloads: "},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()

			require.ErrorIs(t, err, assert.AnError)
			assert.EqualError(t, err, tc.want+assert.AnError.Error())
		})
	}
}

func TestDownloadUsecase_Answered_TellsTheLifecycle(
	t *testing.T,
) {
	told := 0
	jobs := &ucmocks.MockLifecycle{MockLifecycleJobs: ucmocks.MockLifecycleJobs{AnsweredFn: func() { told++ }}}

	NewDownloadUsecase(&ucmocks.MockDownloadQueue{}, jobs).Answered()

	assert.Equal(t, 1, told)
}
