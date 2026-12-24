package commands

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestEnqueue_AnArrowHasOneJobOfAVerbAndOneThatWaits(
	t *testing.T,
) {
	exists := apperrors.ErrAlreadyExists
	again := jobAt("b", downloadjob.StageQueued)
	again.Namespace = frontJob().Namespace

	checkAnswers(t, Enqueue{Job: again}, "download.enqueued.local", answers{exists, exists, exists, nil})
	testCases := []struct {
		name string
		open downloadjob.Job
		want error
	}{
		{"the same is waiting", downloadjob.Job{Verb: downloadjob.VerbUpdate, Stage: downloadjob.StageQueued}, exists},
		{"the same is installing", downloadjob.Job{Verb: downloadjob.VerbUpdate, Stage: downloadjob.StageInstalling}, exists},
		{"another one is downloading", downloadjob.Job{Verb: downloadjob.VerbInstall, Stage: downloadjob.StageDownloading}, exists},
		{"another one is installing", downloadjob.Job{Verb: downloadjob.VerbInstall, Stage: downloadjob.StageInstalling}, nil},
		{"another one has ended", downloadjob.Job{Verb: downloadjob.VerbInstall, Stage: downloadjob.StageDone}, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, Enqueue{Job: downloadjob.Job{Verb: downloadjob.VerbUpdate}}.Validate(queueOfJobs(tc.open)), tc.want)
		})
	}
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
