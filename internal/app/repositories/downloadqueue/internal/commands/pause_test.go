package commands

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestPause_OnlyTheFront(
	t *testing.T,
) {
	checkAnswers(t, Pause{ID: "a"}, "download.paused.local", onlyWaiting())
	checkUnknownJob(t, Pause{ID: "a"})
	require.ErrorIs(t, Pause{ID: "b"}.Validate(fullQueue(false)), apperrors.ErrDownloadNotFront)
}

func TestPause_Leaves(
	t *testing.T,
) {
	checkLeaves(t, []leavesCase{{"the same line, paused", Pause{ID: "a"}, fullQueue(false), *fullQueue(true)}})
}
