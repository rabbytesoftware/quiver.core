package download_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func activeQueue() download.QueueDTO {
	return download.QueueDTO{
		Paused: false,
		Jobs: []download.JobDTO{
			{
				ID: "0d6b8a54-3f1e-4c7d-9b60-2ae5d7f4c913", Namespace: "github.com/char2cs/crowbar@stable",
				Verb: "update", TargetRef: "v1.5.0", Stage: "downloading", Position: new(0), Files: 3,
				Received: 41943040, Total: new(int64(176160768)),
				QueuedAt: time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC),
			},
			{
				ID: "77af2c19-e05b-4d86-8f3a-61b9c4d20e7f", Namespace: "github.com/acme/blender@stable",
				Verb: "install", TargetRef: "v5.1.0", Stage: "queued", Position: new(1), Files: 1,
				Received: 0, Total: nil,
				QueuedAt: time.Date(2026, 12, 23, 14, 2, 40, 0, time.UTC),
			},
		},
	}
}

func TestQueueDTO_Read_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_list.json", activeQueue())
}

func TestQueueDTOFrom_PlacesOnlyTheWaitingJobs(
	t *testing.T,
) {
	queuedAt := time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC)
	finishedAt := queuedAt.Add(time.Minute)
	jobs := []downloadjob.Job{
		{
			ID: "a", Namespace: "github.com/acme/app@stable", Verb: downloadjob.VerbUpdate,
			Target: domain.Available{Ref: "v2", Commit: "c2"}, SwitchTo: "github.com/acme/app@nightly",
			Variables: map[string]string{"TOKEN": "secret"}, Holding: "/held", Stage: downloadjob.StageInstalling,
			WaitingFor: "github.com/acme/app@stable",
			Files:      2, Received: 10, Total: new(int64(10)), QueuedAt: queuedAt,
		},
		{ID: "b", Stage: downloadjob.StageDownloading, QueuedAt: queuedAt},
		{ID: "c", Stage: downloadjob.StageQueued, QueuedAt: queuedAt},
		{
			ID: "d", Stage: downloadjob.StageFailed, QueuedAt: queuedAt, FinishedAt: finishedAt,
			Ending: &downloadjob.Ending{
				Outcome: downloadjob.StageFailed, Code: "download_failed", Message: "a file could not be downloaded",
				Detail: map[string]any{"url": "https://acme.test/app.zip"},
			},
		},
		{
			ID: "e", Stage: downloadjob.StageDone, QueuedAt: queuedAt, FinishedAt: finishedAt,
			Ending: &downloadjob.Ending{Outcome: downloadjob.StageDone},
		},
	}

	assert.Equal(t, download.QueueDTO{Paused: true, Jobs: []download.JobDTO{
		{
			ID: "a", Namespace: "github.com/acme/app@stable", Verb: "update", TargetRef: "v2",
			SwitchTo: "github.com/acme/app@nightly", Stage: "installing", Files: 2, Received: 10,
			Total: new(int64(10)), QueuedAt: queuedAt, WaitingFor: "github.com/acme/app@stable",
		},
		{ID: "b", Stage: "downloading", Position: new(0), QueuedAt: queuedAt},
		{ID: "c", Stage: "queued", Position: new(1), QueuedAt: queuedAt},
		{
			ID: "d", Stage: "failed", QueuedAt: queuedAt, FinishedAt: &finishedAt,
			Failure: &download.FailureDTO{
				Code: "download_failed", Message: "a file could not be downloaded",
				Detail: map[string]any{"url": "https://acme.test/app.zip"},
			},
		},
		{ID: "e", Stage: "done", QueuedAt: queuedAt, FinishedAt: &finishedAt},
	}}, download.QueueDTOFrom(downloadjob.Queue{Paused: true, Jobs: jobs}))
}
