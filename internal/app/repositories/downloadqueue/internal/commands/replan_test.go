package commands

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestReplan_OnlyWhatWaits(
	t *testing.T,
) {
	checkAnswers(t, Replan{ID: "a"}, "download.replanned.local", onlyWaiting())
	checkUnknownJob(t, Replan{ID: "a"})
}

func TestReplan_Leaves(
	t *testing.T,
) {
	replanned := middleJob()
	replanned.Target = domain.Available{Ref: "v2", Commit: "c2"}
	replanned.Retired = []domain.Namespace{"github.com/acme/old@v1"}
	checkLeaves(t, []leavesCase{{
		"the job in its place with another version",
		Replan{ID: "b", Target: replanned.Target, Retired: replanned.Retired},
		fullQueue(false),
		*queueOfJobs(installingJob(), frontJob(), replanned, lastJob(), doneJob()),
	}})
}
