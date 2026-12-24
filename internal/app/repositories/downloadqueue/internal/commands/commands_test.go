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
	total := int64(100)
	return downloadjob.Progress{Files: 2, Received: received, Total: &total}
}

func answers(
	command asynxModels.Command[downloadjob.Queue],
	job downloadjob.Job,
	want error,
) func(t *testing.T) {
	return func(t *testing.T) {
		err := command.Validate(queueOfJobs(job))

		assert.ErrorIs(t, err, want)
		assert.Equal(t, want != nil, errors.Is(err, asynxModels.ErrValidation))
	}
}

func TestCommands_EveryStage(
	t *testing.T,
) {
	const id = "a"
	stages := []downloadjob.Stage{
		downloadjob.StageQueued, downloadjob.StageDownloading, downloadjob.StageInstalling,
		downloadjob.StageDone, downloadjob.StageFailed, downloadjob.StageCancelled,
	}
	stepsStarted := []error{
		nil, nil, apperrors.ErrDownloadAlreadyInstalling,
		apperrors.ErrDownloadFinished, apperrors.ErrDownloadFinished, apperrors.ErrDownloadFinished,
	}
	violation := apperrors.ErrStateViolation
	failed := downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "interrupted"}
	again := jobAt("b", downloadjob.StageQueued)
	again.Namespace = jobAt(id, downloadjob.StageQueued).Namespace
	testCases := []struct {
		name    string
		command asynxModels.Command[downloadjob.Queue]
		event   string
		want    []error
	}{
		{
			"enqueue the same arrow",
			Enqueue{Job: again},
			"download.enqueued.local",
			[]error{apperrors.ErrAlreadyExists, apperrors.ErrAlreadyExists, apperrors.ErrAlreadyExists, nil, nil, nil},
		},
		{
			"advance to queued",
			AdvanceStage{ID: id, Stage: downloadjob.StageQueued},
			"download.advanced.local",
			[]error{violation, nil, violation, violation, violation, violation},
		},
		{
			"advance to downloading",
			AdvanceStage{ID: id, Stage: downloadjob.StageDownloading},
			"download.advanced.local",
			[]error{nil, violation, violation, violation, violation, violation},
		},
		{
			"advance to installing",
			AdvanceStage{ID: id, Stage: downloadjob.StageInstalling},
			"download.advanced.local",
			[]error{nil, nil, violation, violation, violation, violation},
		},
		{
			"advance to an end",
			AdvanceStage{ID: id, Stage: downloadjob.StageDone},
			"download.advanced.local",
			[]error{violation, violation, violation, violation, violation, violation},
		},
		{"replan", Replan{ID: id}, "download.replanned.local", stepsStarted},
		{"pause", Pause{ID: id}, "download.paused.local", stepsStarted},
		{"resume", Resume{ID: id}, "download.resumed.local", stepsStarted},
		{"move", Move{ID: id}, "download.moved.local", stepsStarted},
		{"cancel", Cancel{ID: id, History: historyKept}, "download.cancelled.local", stepsStarted},
		{
			"finish",
			Finish{ID: id, Ending: failed, History: historyKept},
			"download.finished.local",
			[]error{nil, nil, nil, apperrors.ErrDownloadFinished, apperrors.ErrDownloadFinished, apperrors.ErrDownloadFinished},
		},
		{"clear finished", ClearFinished{}, "download.cleared.local", []error{nil, nil, nil, nil, nil, nil}},
	}
	for _, tc := range testCases {
		for at, stage := range stages {
			t.Run(tc.name+" when "+string(stage), answers(tc.command, jobAt(id, stage), tc.want[at]))
		}
		assert.Equal(t, tc.event, tc.command.EventName())
		assert.Equal(t, LocalQueue, tc.command.AggregateID())
		assert.True(t, tc.command.ShouldSnapshot())
	}
}

func TestCommands_NoSuchJob(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		command asynxModels.Command[downloadjob.Queue]
	}{
		{"advance", AdvanceStage{ID: "gone", Stage: downloadjob.StageDownloading}},
		{"replan", Replan{ID: "gone"}},
		{"pause", Pause{ID: "gone"}},
		{"resume", Resume{ID: "gone"}},
		{"move", Move{ID: "gone"}},
		{"cancel", Cancel{ID: "gone"}},
		{"finish", Finish{ID: "gone"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, tc.command.Validate(nil), apperrors.ErrDownloadNotFound)
			assert.ErrorIs(t, tc.command.Validate(queueOfJobs(jobAt("a", downloadjob.StageQueued))), apperrors.ErrDownloadNotFound)
		})
	}
}

func TestCommands_RefusedByTheRestOfTheQueue(
	t *testing.T,
) {
	downloading, queued := jobAt("a", downloadjob.StageDownloading), jobAt("b", downloadjob.StageQueued)
	paused := queueOfJobs(queued)
	paused.Paused = true
	pausedDownload := queueOfJobs(downloading)
	pausedDownload.Paused = true
	testCases := []struct {
		name    string
		command asynxModels.Command[downloadjob.Queue]
		queue   *downloadjob.Queue
		want    error
	}{
		{"a second download", AdvanceStage{ID: "b", Stage: downloadjob.StageDownloading}, queueOfJobs(downloading, queued), apperrors.ErrStateViolation},
		{"a download while paused", AdvanceStage{ID: "b", Stage: downloadjob.StageDownloading}, paused, apperrors.ErrStateViolation},
		{"the steps of a paused download", AdvanceStage{ID: "a", Stage: downloadjob.StageInstalling}, pausedDownload, apperrors.ErrStateViolation},
		{"pausing another than the front", Pause{ID: "b"}, queueOfJobs(downloading, queued), apperrors.ErrDownloadNotFront},
		{"resuming another than the front", Resume{ID: "b"}, queueOfJobs(downloading, queued), apperrors.ErrDownloadNotFront},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, tc.command.Validate(tc.queue), tc.want)
		})
	}
	assert.NoError(t, AdvanceStage{ID: "b", Stage: downloadjob.StageInstalling}.Validate(paused), "a job with nothing to fetch does not wait for a pause")
}

func TestCommands_WhatTheyLeave(
	t *testing.T,
) {
	installing, front, back := jobAt("i", downloadjob.StageInstalling), jobAt("a", downloadjob.StageDownloading), jobAt("b", downloadjob.StageQueued)
	last := jobAt("c", downloadjob.StageQueued)
	done := jobAt("d", downloadjob.StageDone)
	full := func(paused bool) *downloadjob.Queue {
		return &downloadjob.Queue{Paused: paused, Jobs: []downloadjob.Job{installing, front, back, last, done}}
	}
	measuredFront := measured(front, progressOf(40))
	measuredFront.Stage = downloadjob.StageInstalling
	replanned := back
	replanned.Target = domain.Available{Ref: "v2", Commit: "c2"}
	replanned.Retired = []domain.Namespace{"github.com/acme/old@v1"}
	failed := downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "download_failed", Message: "no", Detail: map[string]any{"url": "u"}}
	testCases := []struct {
		name    string
		command asynxModels.Command[downloadjob.Queue]
		before  *downloadjob.Queue
		want    downloadjob.Queue
	}{
		{"the first job", Enqueue{Job: jobAt("a", "")}, nil, *queueOfJobs(jobAt("a", downloadjob.StageQueued))},
		{
			"a new job waits behind the others",
			Enqueue{Job: jobAt("n", "")},
			full(true),
			downloadjob.Queue{Paused: true, Jobs: []downloadjob.Job{installing, front, back, last, jobAt("n", downloadjob.StageQueued), done}},
		},
		{
			"a job that starts its steps leaves the line",
			AdvanceStage{ID: "a", Stage: downloadjob.StageInstalling, Progress: progressOf(40)},
			full(false),
			*queueOfJobs(installing, measuredFront, back, last, done),
		},
		{
			"a pause ends with the last job that waits",
			AdvanceStage{ID: "b", Stage: downloadjob.StageInstalling},
			&downloadjob.Queue{Paused: true, Jobs: []downloadjob.Job{back}}, *queueOfJobs(jobAt("b", downloadjob.StageInstalling)),
		},
		{"another version", Replan{ID: "b", Target: replanned.Target, Retired: replanned.Retired}, full(false), *queueOfJobs(installing, front, replanned, last, done)},
		{"paused", Pause{ID: "a"}, full(false), *full(true)},
		{"resumed", Resume{ID: "a"}, full(true), *full(false)},
		{"moved to the front ends a pause", Move{ID: "c"}, full(true), *queueOfJobs(installing, last, front, back, done)},
		{"the front moved to the front", Move{ID: "a"}, full(true), *full(false)},
		{
			"moved behind keeps a pause",
			Move{ID: "c", Position: 1},
			full(true),
			downloadjob.Queue{Paused: true, Jobs: []downloadjob.Job{installing, front, last, back, done}},
		},
		{"moved past the end", Move{ID: "a", Position: 99}, full(false), *queueOfJobs(installing, back, last, front, done)},
		{"moved before the start", Move{ID: "b", Position: -1}, full(false), *queueOfJobs(installing, back, front, last, done)},
		{"moved beside installing jobs only", Move{ID: "a", Position: 3}, queueOfJobs(installing, front), *queueOfJobs(installing, front)},
		{
			"cancelled",
			Cancel{ID: "b", Progress: progressOf(10), At: finishedAt(), History: historyKept},
			full(false),
			*queueOfJobs(installing, front, last, endedJob("b", downloadjob.Ending{Outcome: downloadjob.StageCancelled}, progressOf(10)), done),
		},
		{
			"failed, and only so many are kept",
			Finish{ID: "i", Ending: failed, Progress: progressOf(100), At: finishedAt(), History: 1},
			full(false),
			*queueOfJobs(front, back, last, endedJob("i", failed, progressOf(100))),
		},
		{"cleared", ClearFinished{}, full(true), downloadjob.Queue{Paused: true, Jobs: []downloadjob.Job{installing, front, back, last}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before := queueOf(tc.before)
			require.NoError(t, tc.command.Validate(tc.before))

			assert.Equal(t, tc.want, tc.command.EmitEvent(tc.before))

			assert.Equal(t, before, queueOf(tc.before), "the queue before stays as it was")
		})
	}
}
