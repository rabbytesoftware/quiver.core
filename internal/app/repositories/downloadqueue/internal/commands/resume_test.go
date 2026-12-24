package commands

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestResume_OnlyTheFront(
	t *testing.T,
) {
	checkAnswers(t, Resume{ID: "a"}, "download.resumed.local", onlyWaiting())
	checkUnknownJob(t, Resume{ID: "a"})
	require.ErrorIs(t, Resume{ID: "b"}.Validate(fullQueue(true)), apperrors.ErrDownloadNotFront)
}

func TestResume_Leaves(
	t *testing.T,
) {
	checkLeaves(t, []leavesCase{{"the same line, going on", Resume{ID: "a"}, fullQueue(true), *fullQueue(false)}})
}
