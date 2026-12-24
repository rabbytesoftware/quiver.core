package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

func returned(
	outcome string,
) apidto.ArrowRuntimeDTO {
	return apidto.ArrowRuntimeDTO{State: "ready", LastReturn: &apidto.ReturnDTO{Method: "_install", Outcome: outcome}}
}

func lastOf(
	stream <-chan flow.Event[output.Run],
) (last flow.Event[output.Run]) {
	for event := range stream {
		last = event
	}
	return last
}

func TestFollowing_TheJobAndTheRunDecideTogether(
	t *testing.T,
) {
	downloadFailed := &download.FailureDTO{Code: "download_failed", Message: "no answer"}
	releaseMoved := &download.FailureDTO{Code: "release_moved", Message: "the release changed"}
	testCases := []struct {
		name   string
		events []apidto.ArrowRuntimeDTO
		job    download.JobDTO
		want   string
	}{
		{"done", []apidto.ArrowRuntimeDTO{returned("success")}, ended("done", nil), ""},
		{"no run came", nil, ended("failed", downloadFailed), "install github.com/user/app: no answer"},
		{
			"the run was not kept",
			[]apidto.ArrowRuntimeDTO{returned("success")},
			ended("failed", releaseMoved),
			"install github.com/user/app: the release changed",
		},
		{
			"the run failed",
			[]apidto.ArrowRuntimeDTO{returned("failed")},
			ended("failed", &download.FailureDTO{Code: "step_failed"}), "install github.com/user/app: failed (state ready)",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			events := make(chan apidto.ArrowRuntimeDTO, len(tc.events))
			for _, evt := range tc.events {
				events <- evt
			}
			run := following{
				ns: "github.com/user/app", op: "install", events: events,
				job: followedJob{id: "a", subject: subject, queues: queuesOf(tc.job)},
			}

			last := lastOf(run.stream(t.Context()))

			if tc.want != "" {
				require.Equal(t, flow.EventFailed, last.Kind)
				assert.EqualError(t, last.Err, tc.want)
				return
			}
			require.NoError(t, last.Err)
			assert.Equal(t, output.Run{
				Subject: "github.com/user/app", Method: "install", Outcome: "success", State: "ready",
				Steps: []apidto.StepProgressDTO{}, At: last.Final.At,
			}, *last.Final)
		})
	}
}
