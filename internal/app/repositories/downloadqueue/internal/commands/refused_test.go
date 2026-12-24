package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestRefused_KeepsItsReason(
	t *testing.T,
) {
	err := refused(apperrors.ErrDownloadFinished)

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	require.ErrorIs(t, err, apperrors.ErrDownloadFinished)
}

func TestRequireFrontOrDownloading(
	t *testing.T,
) {
	testCases := []struct {
		id   string
		want error
	}{
		{"a", nil},
		{"b", apperrors.ErrDownloadNotFront},
		{"i", apperrors.ErrDownloadAlreadyInstalling},
		{"d", apperrors.ErrDownloadFinished},
		{"gone", apperrors.ErrDownloadNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.id, func(t *testing.T) {
			require.ErrorIs(t, requireFrontOrDownloading(fullQueue(false), tc.id), tc.want)
		})
	}
}

func TestRequireFrontOrDownloading_OneBehindAWaitingJob(
	t *testing.T,
) {
	queue := queueOfJobs(jobAt("a", downloadjob.StageQueued), jobAt("b", downloadjob.StageDownloading), jobAt("c", downloadjob.StageQueued))

	require.NoError(t, requireFrontOrDownloading(queue, "a"))
	require.NoError(t, requireFrontOrDownloading(queue, "b"))
	require.ErrorIs(t, requireFrontOrDownloading(queue, "c"), apperrors.ErrDownloadNotFront)
}
