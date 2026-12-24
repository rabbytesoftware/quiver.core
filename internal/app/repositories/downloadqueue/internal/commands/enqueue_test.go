package commands

import (
	"testing"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestEnqueue_AnArrowHasOneUnfinishedJob(
	t *testing.T,
) {
	exists := apperrors.ErrAlreadyExists
	again := jobAt("b", downloadjob.StageQueued)
	again.Namespace = frontJob().Namespace

	checkAnswers(t, Enqueue{Job: again}, "download.enqueued.local", answers{exists, exists, exists, nil})
}

func TestEnqueue_Leaves(
	t *testing.T,
) {
	checkLeaves(t, []leavesCase{
		{"the first job", Enqueue{Job: jobAt("a", "")}, nil, *queueOfJobs(jobAt("a", downloadjob.StageQueued))},
		{
			"a new job behind the others",
			Enqueue{Job: jobAt("n", "")},
			fullQueue(true),
			*pausedQueueOf(installingJob(), frontJob(), middleJob(), lastJob(), jobAt("n", downloadjob.StageQueued), doneJob()),
		},
	})
}
