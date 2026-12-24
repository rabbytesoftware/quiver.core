package commands

import (
	"testing"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestRecordSteps_OnlyWhatInstalls(
	t *testing.T,
) {
	early := apperrors.ErrStateViolation
	checkAnswers(t, RecordSteps{ID: "a"}, "download.stepped.local", answers{queued: early, downloading: early, finished: early})
	checkUnknownJob(t, RecordSteps{ID: "a"})
}

func TestRecordSteps_Leaves(
	t *testing.T,
) {
	stepped := installingJob()
	stepped.Stepped = true
	checkLeaves(t, []leavesCase{{
		"the job in its place, with its steps behind it",
		RecordSteps{ID: stepped.ID},
		fullQueue(false),
		*queueOfJobs(stepped, frontJob(), middleJob(), lastJob(), doneJob()),
	}})
}
