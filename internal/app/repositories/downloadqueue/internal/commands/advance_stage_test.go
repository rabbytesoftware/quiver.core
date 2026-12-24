package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestAdvanceStage_WhereEachStageMayGo(
	t *testing.T,
) {
	violation := apperrors.ErrStateViolation
	never := answers{violation, violation, violation, violation}
	testCases := []struct {
		to   downloadjob.Stage
		want answers
	}{
		{downloadjob.StageQueued, answers{violation, nil, violation, violation}},
		{downloadjob.StageDownloading, answers{nil, nil, violation, violation}},
		{downloadjob.StageInstalling, answers{nil, nil, violation, violation}},
		{downloadjob.StageDone, never},
	}
	for _, tc := range testCases {
		t.Run(string(tc.to), func(t *testing.T) {
			checkAnswers(t, AdvanceStage{ID: "a", Stage: tc.to}, "download.advanced.local", tc.want)
		})
	}
	checkUnknownJob(t, AdvanceStage{ID: "a", Stage: downloadjob.StageDownloading})
}

func TestAdvanceStage_TheRestOfTheQueueHasASay(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		command AdvanceStage
		queue   *downloadjob.Queue
		want    error
	}{
		{"a second download", AdvanceStage{ID: "b", Stage: downloadjob.StageDownloading}, queueOfJobs(frontJob(), middleJob()), apperrors.ErrStateViolation},
		{"a download while paused", AdvanceStage{ID: "b", Stage: downloadjob.StageDownloading}, pausedQueueOf(middleJob()), apperrors.ErrStateViolation},
		{"the steps of a paused download", AdvanceStage{ID: "a", Stage: downloadjob.StageInstalling}, pausedQueueOf(frontJob()), apperrors.ErrStateViolation},
		{"nothing to fetch while paused", AdvanceStage{ID: "b", Stage: downloadjob.StageInstalling}, pausedQueueOf(middleJob()), nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, tc.command.Validate(tc.queue), tc.want)
		})
	}
}

func TestAdvanceStage_Leaves(
	t *testing.T,
) {
	started := measured(jobAt("a", downloadjob.StageInstalling), progressOf(40))
	checkLeaves(t, []leavesCase{
		{
			"a job that starts its steps leaves the line",
			AdvanceStage{ID: "a", Stage: downloadjob.StageInstalling, Progress: progressOf(40)},
			fullQueue(false),
			*queueOfJobs(installingJob(), started, middleJob(), lastJob(), doneJob()),
		},
		{
			"a pause ends with the last job that waits",
			AdvanceStage{ID: "b", Stage: downloadjob.StageInstalling},
			pausedQueueOf(middleJob()),
			*queueOfJobs(jobAt("b", downloadjob.StageInstalling)),
		},
	})
}

func TestAdvanceStage_ADownloadIsAlwaysAtTheFront(
	t *testing.T,
) {
	downloading := jobAt("c", downloadjob.StageDownloading)
	testCases := []struct {
		name  string
		queue *downloadjob.Queue
	}{
		{"one that begins behind others", queueOfJobs(installingJob(), middleJob(), jobAt("w", downloadjob.StageQueued), lastJob(), doneJob())},
		{"one that runs already", queueOfJobs(installingJob(), middleJob(), jobAt("w", downloadjob.StageQueued), downloading, doneJob())},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			command := AdvanceStage{ID: "c", Stage: downloadjob.StageDownloading}

			require.NoError(t, command.Validate(tc.queue))

			want := *queueOfJobs(installingJob(), measured(downloading, downloadjob.Progress{}), middleJob(), jobAt("w", downloadjob.StageQueued), doneJob())
			assert.Equal(t, want, command.EmitEvent(tc.queue))
		})
	}
}
