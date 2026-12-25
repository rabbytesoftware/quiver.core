package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestArranged_InstallingThenWaitingThenFinished(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		before *downloadjob.Queue
		want   *downloadjob.Queue
	}{
		{
			"each group keeps its order",
			pausedQueueOf(doneJob(), lastJob(), middleJob(), installingJob()),
			pausedQueueOf(installingJob(), lastJob(), middleJob(), doneJob()),
		},
		{"no pause without a job that waits", pausedQueueOf(doneJob(), installingJob()), queueOfJobs(installingJob(), doneJob())},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, *tc.want, arranged(*tc.before))
		})
	}
}

func TestEnded_KeepsOnlySoManyFinishedJobs(
	t *testing.T,
) {
	cancelled := downloadjob.Ending{Outcome: downloadjob.StageCancelled}
	ending := middleJob()
	ending.Ending = &cancelled
	last := endedJob("b", cancelled, downloadjob.Progress{})
	last.FinishedAt = ending.FinishedAt

	testCases := []struct {
		name    string
		history int
		want    *downloadjob.Queue
	}{
		{"none", 0, queueOfJobs(installingJob(), frontJob(), lastJob())},
		{"one", 1, queueOfJobs(installingJob(), frontJob(), lastJob(), last)},
		{"more than there are", 9, queueOfJobs(installingJob(), frontJob(), lastJob(), last, doneJob())},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, *tc.want, ended(fullQueue(false), ending, tc.history))
		})
	}
}
