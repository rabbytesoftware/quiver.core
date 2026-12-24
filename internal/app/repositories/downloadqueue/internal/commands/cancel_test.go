package commands

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestCancel_OnlyWhatWaits(
	t *testing.T,
) {
	checkAnswers(t, Cancel{ID: "a", History: historyKept}, "download.cancelled.local", onlyWaiting())
	checkUnknownJob(t, Cancel{ID: "a"})
}

func TestCancel_Leaves(
	t *testing.T,
) {
	cancelled := endedJob("b", downloadjob.Ending{Outcome: downloadjob.StageCancelled}, progressOf(10))
	checkLeaves(t, []leavesCase{{
		"the job as the last that ended",
		Cancel{ID: "b", Progress: progressOf(10), At: finishedAt(), History: historyKept},
		fullQueue(false),
		*queueOfJobs(installingJob(), frontJob(), lastJob(), cancelled, doneJob()),
	}})
}
