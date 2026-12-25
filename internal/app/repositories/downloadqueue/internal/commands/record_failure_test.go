package commands

import (
	"testing"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestRecordFailure_OnlyWhatInstalls(
	t *testing.T,
) {
	early := apperrors.ErrStateViolation
	checkAnswers(t, RecordFailure{ID: "a"}, "download.failing.local", answers{queued: early, downloading: early, finished: early})
	checkUnknownJob(t, RecordFailure{ID: "a"})
}

func TestRecordFailure_Leaves(
	t *testing.T,
) {
	reason := downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "dependency_failed"}
	failing := installingJob()
	failing.Reason = &reason
	checkLeaves(t, []leavesCase{{
		"the job in its place, with why it can't go on",
		RecordFailure{ID: failing.ID, Reason: reason},
		fullQueue(false),
		*queueOfJobs(failing, frontJob(), middleJob(), lastJob(), doneJob()),
	}})
}
