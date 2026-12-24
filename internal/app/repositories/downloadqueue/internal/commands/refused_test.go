package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestRefused_KeepsItsReason(
	t *testing.T,
) {
	err := refused(apperrors.ErrDownloadFinished)

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	require.ErrorIs(t, err, apperrors.ErrDownloadFinished)
}

func TestRequireFront(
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
			require.ErrorIs(t, requireFront(fullQueue(false), tc.id), tc.want)
		})
	}
}
