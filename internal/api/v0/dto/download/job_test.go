package download_test

import (
	"testing"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func TestJobDTO_ASwitchThatWaitsForAnOpenApp_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_job_waiting.json", download.JobDTO{
		ID: "a1d94f30-26be-4f0e-8c0b-3b7de1905c44", Namespace: "github.com/char2cs/crowbar@stable",
		Verb: "switch", TargetRef: "nightly-2026-12-23", SwitchTo: "github.com/char2cs/crowbar@nightly",
		WaitingFor: "github.com/char2cs/crowbar@stable", Stage: "installing",
		Files: 3, Received: 176160768, Total: new(int64(176160768)),
		QueuedAt: time.Date(2026, 12, 23, 13, 44, 30, 0, time.UTC),
	})
}

func TestJobDTO_FinishedJobs_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_jobs_finished.json", []download.JobDTO{
		{
			ID: "5f0c1d6e-7a3b-4c58-9d21-0e4b8f6a2c71", Namespace: "github.com/acme/site@stable",
			Verb: "install", TargetRef: "v2.0.1", Stage: "done", Files: 2,
			Received: 20971520, Total: new(int64(20971520)),
			QueuedAt:   time.Date(2026, 12, 23, 13, 40, 2, 0, time.UTC),
			FinishedAt: new(time.Date(2026, 12, 23, 13, 41, 17, 0, time.UTC)),
		},
		{
			ID: "a1d94f30-26be-4f0e-8c0b-3b7de1905c44", Namespace: "github.com/char2cs/crowbar@stable",
			Verb: "switch", TargetRef: "nightly-2026-12-23", SwitchTo: "github.com/char2cs/crowbar@nightly",
			Stage: "failed", Files: 3, Received: 176160768, Total: new(int64(176160768)),
			QueuedAt:   time.Date(2026, 12, 23, 13, 44, 30, 0, time.UTC),
			FinishedAt: new(time.Date(2026, 12, 23, 13, 46, 5, 0, time.UTC)),
			Failure: &download.FailureDTO{
				Code: "checksum_mismatch", Message: "a file is not the one the manifest names",
				Detail: map[string]any{"url": "https://github.com/char2cs/crowbar/releases/download/nightly/crowbar.zip"},
			},
		},
		{
			ID: "c83e7b52-914d-4a6f-b7f8-52d06c9e1a08", Namespace: "github.com/acme/shop@stable",
			Verb: "update", TargetRef: "v3.1.0", Stage: "failed", Files: 1,
			Received: 5242880, Total: new(int64(5242880)),
			QueuedAt:   time.Date(2026, 12, 23, 13, 50, 0, 0, time.UTC),
			FinishedAt: new(time.Date(2026, 12, 23, 13, 51, 12, 0, time.UTC)),
			Failure:    &download.FailureDTO{Code: "step_failed", Message: "a step of the arrow failed"},
		},
		{
			ID: "e4b20f9d-6c17-4d3a-a5e2-9f81c70b3d56", Namespace: "github.com/acme/blender@stable",
			Verb: "install", TargetRef: "v5.1.0", Stage: "cancelled", Files: 1,
			Received: 1048576, Total: nil,
			QueuedAt:   time.Date(2026, 12, 23, 13, 55, 0, 0, time.UTC),
			FinishedAt: new(time.Date(2026, 12, 23, 13, 55, 41, 0, time.UTC)),
		},
	})
}
