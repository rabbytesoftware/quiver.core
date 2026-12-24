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

func followingOf(
	job download.JobDTO,
	runs ...apidto.ArrowRuntimeDTO,
) following {
	events := make(chan apidto.ArrowRuntimeDTO, len(runs))
	for _, run := range runs {
		events <- run
	}
	return following{
		ns: "github.com/user/app", op: "install", events: events,
		job: followedJob{id: "a", subject: subject, queues: queuesOf(job)},
	}
}

func TestFollowing_AJobThatIsDone_EndsWithItsRun(
	t *testing.T,
) {
	last := lastOf(followingOf(ended("done", nil), returned("success")).stream(t.Context()))

	require.NoError(t, last.Err)
	assert.Equal(t, output.Run{
		Subject: "github.com/user/app", Method: "install", Outcome: "success", State: "ready",
		Steps: []apidto.StepProgressDTO{}, At: last.Final.At,
	}, *last.Final)
}

func TestFollowing_AFailureOfTheJobOrOfTheRun(
	t *testing.T,
) {
	downloadFailed := &download.FailureDTO{Code: "download_failed", Message: "no answer"}
	releaseMoved := &download.FailureDTO{Code: "release_moved", Message: "the release changed"}
	stepFailed := &download.FailureDTO{Code: "step_failed"}
	testCases := []struct {
		name string
		run  following
		want string
	}{
		{"no run came", followingOf(ended("failed", downloadFailed)), "install github.com/user/app: no answer"},
		{
			"the run was not kept",
			followingOf(ended("failed", releaseMoved), returned("success")),
			"install github.com/user/app: the release changed",
		},
		{
			"the run failed",
			followingOf(ended("failed", stepFailed), returned("failed")),
			"install github.com/user/app: failed (state ready)",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			last := lastOf(tc.run.stream(t.Context()))

			require.Equal(t, flow.EventFailed, last.Kind)
			assert.EqualError(t, last.Err, tc.want)
		})
	}
}
