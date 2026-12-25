package commands

import (
	"testing"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func waitingForItsApp() downloadjob.Job {
	job := installingJob()
	job.WaitingFor = job.Namespace
	return job
}

func TestAwaitClosing_OnlyWhatInstalls(
	t *testing.T,
) {
	early := apperrors.ErrStateViolation
	checkAnswers(t, AwaitClosing{ID: "a"}, "download.waiting.local", answers{queued: early, downloading: early, finished: early})
	checkUnknownJob(t, AwaitClosing{ID: "a"})
}

func TestAwaitClosing_Leaves(
	t *testing.T,
) {
	waiting := waitingForItsApp()
	checkLeaves(t, []leavesCase{{
		"the job in its place, with the app it waits for",
		AwaitClosing{ID: waiting.ID, App: waiting.Namespace},
		fullQueue(false),
		*queueOfJobs(waiting, frontJob(), middleJob(), lastJob(), doneJob()),
	}})
}
