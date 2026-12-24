package commands

import (
	"errors"
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const historyKept = 3

func finishedAt() time.Time {
	return time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
}

func jobAt(
	id string,
	stage downloadjob.Stage,
) downloadjob.Job {
	return downloadjob.Job{
		ID: id, Namespace: domain.Namespace("github.com/acme/" + id + "@v1"), Stage: stage,
		Variables: map[string]string{"TOKEN": "secret"},
	}
}

func queueOfJobs(
	jobs ...downloadjob.Job,
) *downloadjob.Queue {
	return &downloadjob.Queue{Jobs: jobs}
}

func pausedQueueOf(
	jobs ...downloadjob.Job,
) *downloadjob.Queue {
	return &downloadjob.Queue{Paused: true, Jobs: jobs}
}

func endedJob(
	id string,
	ending downloadjob.Ending,
	progress downloadjob.Progress,
) downloadjob.Job {
	job := jobAt(id, ending.Outcome)
	job.Variables = nil
	job.Ending = &ending
	job.FinishedAt = finishedAt()
	return measured(job, progress)
}

func progressOf(
	received int64,
) downloadjob.Progress {
	return downloadjob.Progress{Files: 2, Received: received, Total: new(int64(100))}
}

func installingJob() downloadjob.Job {
	return jobAt("i", downloadjob.StageInstalling)
}

func frontJob() downloadjob.Job {
	return jobAt("a", downloadjob.StageDownloading)
}

func middleJob() downloadjob.Job {
	return jobAt("b", downloadjob.StageQueued)
}

func lastJob() downloadjob.Job {
	return jobAt("c", downloadjob.StageQueued)
}

func doneJob() downloadjob.Job {
	return jobAt("d", downloadjob.StageDone)
}

func fullQueue(
	paused bool,
) *downloadjob.Queue {
	return &downloadjob.Queue{
		Paused: paused,
		Jobs:   []downloadjob.Job{installingJob(), frontJob(), middleJob(), lastJob(), doneJob()},
	}
}

type answers struct {
	queued      error
	downloading error
	installing  error
	finished    error
}

func onlyWaiting() answers {
	return answers{
		installing: apperrors.ErrDownloadAlreadyInstalling,
		finished:   apperrors.ErrDownloadFinished,
	}
}

func checkAnswers(
	t *testing.T,
	command asynxModels.Command[downloadjob.Queue],
	event string,
	want answers,
) {
	t.Helper()
	answered := map[downloadjob.Stage]error{
		downloadjob.StageQueued:      want.queued,
		downloadjob.StageDownloading: want.downloading,
		downloadjob.StageInstalling:  want.installing,
		downloadjob.StageDone:        want.finished,
		downloadjob.StageFailed:      want.finished,
		downloadjob.StageCancelled:   want.finished,
	}
	for stage, reason := range answered {
		err := command.Validate(queueOfJobs(jobAt("a", stage)))
		require.ErrorIs(t, err, reason, stage)
		assert.Equal(t, reason != nil, errors.Is(err, asynxModels.ErrValidation), stage)
	}
	assert.Equal(t, event, command.EventName())
	assert.Equal(t, LocalQueue, command.AggregateID())
	assert.True(t, command.ShouldSnapshot())
}

func checkUnknownJob(
	t *testing.T,
	command asynxModels.Command[downloadjob.Queue],
) {
	t.Helper()
	require.ErrorIs(t, command.Validate(nil), apperrors.ErrDownloadNotFound)
	require.ErrorIs(t, command.Validate(queueOfJobs(jobAt("other", downloadjob.StageQueued))), apperrors.ErrDownloadNotFound)
}

type leavesCase struct {
	name    string
	command asynxModels.Command[downloadjob.Queue]
	before  *downloadjob.Queue
	want    downloadjob.Queue
}

func checkLeaves(
	t *testing.T,
	testCases []leavesCase,
) {
	t.Helper()
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before := queueOf(tc.before)
			require.NoError(t, tc.command.Validate(tc.before))

			assert.Equal(t, tc.want, tc.command.EmitEvent(tc.before))

			assert.Equal(t, before, queueOf(tc.before), "the queue before stays as it was")
		})
	}
}
