package rule_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestRefused_KeepsItsReason(
	t *testing.T,
) {
	err := rule.Refused(apperrors.ErrDownloadFinished)

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	require.ErrorIs(t, err, apperrors.ErrDownloadFinished)
}

func TestRules(
	t *testing.T,
) {
	queue := downloadjob.Queue{Jobs: []downloadjob.Job{
		{ID: "installing", Stage: downloadjob.StageInstalling},
		{ID: "front", Stage: downloadjob.StageDownloading},
		{ID: "behind", Stage: downloadjob.StageQueued},
		{ID: "done", Stage: downloadjob.StageDone},
	}}
	testCases := []struct {
		id         string
		waiting    error
		front      error
		installing error
	}{
		{"front", nil, nil, apperrors.ErrStateViolation},
		{"behind", nil, apperrors.ErrDownloadNotFront, apperrors.ErrStateViolation},
		{"installing", apperrors.ErrDownloadAlreadyInstalling, apperrors.ErrDownloadAlreadyInstalling, nil},
		{"done", apperrors.ErrDownloadFinished, apperrors.ErrDownloadFinished, apperrors.ErrStateViolation},
		{"gone", apperrors.ErrDownloadNotFound, apperrors.ErrDownloadNotFound, apperrors.ErrDownloadNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.id, func(t *testing.T) {
			assert.ErrorIs(t, rule.RequireWaiting(queue, tc.id), tc.waiting)
			assert.ErrorIs(t, rule.RequireFront(queue, tc.id), tc.front)
			assert.ErrorIs(t, rule.RequireInstalling(queue, tc.id), tc.installing)
		})
	}
}
