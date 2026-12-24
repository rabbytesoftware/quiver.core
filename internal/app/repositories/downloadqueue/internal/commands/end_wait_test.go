package commands

import (
	"testing"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestEndWait_OnlyWhatInstalls(
	t *testing.T,
) {
	early := apperrors.ErrStateViolation
	checkAnswers(t, EndWait{ID: "a"}, "download.continued.local", answers{queued: early, downloading: early, finished: early})
	checkUnknownJob(t, EndWait{ID: "a"})
}

func TestEndWait_Leaves(
	t *testing.T,
) {
	checkLeaves(t, []leavesCase{{
		"the job in its place, waiting for nothing",
		EndWait{ID: "i"},
		queueOfJobs(waitingForItsApp(), frontJob()),
		*queueOfJobs(installingJob(), frontJob()),
	}})
}
