package runtime

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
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
	latest := apidto.ArrowRuntimeDTO{State: "ready"}
	for _, run := range runs {
		latest = run
	}
	return following{
		ns: "github.com/user/app", op: "install", method: "install", events: eventsOf(runs...),
		job:  followedJob{id: "a", subject: subject, queues: queuesOf(job)},
		read: func(context.Context, string) (apidto.ArrowRuntimeDTO, error) { return latest, nil },
	}
}

func eventsOf(
	runs ...apidto.ArrowRuntimeDTO,
) <-chan apidto.ArrowRuntimeDTO {
	events := make(chan apidto.ArrowRuntimeDTO, len(runs))
	for _, run := range runs {
		events <- run
	}
	return events
}

func successOf(
	last flow.Event[output.Run],
) output.Run {
	return output.Run{
		Subject: "github.com/user/app", Method: "install", Outcome: "success", State: "ready",
		Steps: []apidto.StepProgressDTO{}, At: last.Final.At,
	}
}

func TestFollowing_AJobThatIsDone_EndsWithItsRun(
	t *testing.T,
) {
	last := lastOf(followingOf(ended("done", nil), returned("success")).stream(t.Context()))

	require.NoError(t, last.Err)
	assert.Equal(t, successOf(last), *last.Final)
}

func TestFollowing_AJobThatIsDoneWithoutARun_Ends(
	t *testing.T,
) {
	earlier := returned("success")
	run := followingOf(ended("done", nil), earlier)
	run.previous = earlier

	last := lastOf(run.stream(t.Context()))

	require.NoError(t, last.Err)
	assert.Equal(t, successOf(last), *last.Final)
}

func noting(
	asked *string,
) readRuntime {
	return func(
		_ context.Context,
		ns string,
	) (apidto.ArrowRuntimeDTO, error) {
		*asked = ns
		return returned("success"), nil
	}
}

func TestFollowing_ASwitch_ReadsTheNameTheArrowHasNow(
	t *testing.T,
) {
	tests := []struct {
		name    string
		stage   string
		failure *download.FailureDTO
		want    string
	}{
		{name: "it is done", stage: "done", want: "github.com/user/app@nightly"},
		{name: "its steps failed", stage: "failed", failure: &download.FailureDTO{Code: "step_failed"}, want: "github.com/user/app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := ended(tt.stage, tt.failure)
			job.SwitchTo = "github.com/user/app@nightly"
			run, asked := followingOf(job), ""
			run.read = noting(&asked)

			lastOf(run.stream(t.Context()))

			assert.Equal(t, tt.want, asked)
		})
	}
}

func TestFollowing_ACoreWithoutAQueue_EndsWithTheRunOfTheStream(
	t *testing.T,
) {
	run := followingOf(download.JobDTO{}, apidto.ArrowRuntimeDTO{State: "installing"}, returned("success"))
	run.job = followedJob{}

	last := lastOf(run.stream(t.Context()))

	require.NoError(t, last.Err)
	assert.Equal(t, successOf(last), *last.Final)
}

func TestFollowing_ARunShowsEachOfItsSteps(
	t *testing.T,
) {
	unpack := func(status string) []apidto.StepProgressDTO {
		return []apidto.StepProgressDTO{{Title: "Unpack", Status: status}}
	}
	ending := returned("success")
	ending.LastReturn.Steps = unpack("success")
	active := apidto.ArrowRuntimeDTO{ActiveRun: &apidto.RunRecordDTO{Method: "_install", Steps: unpack("running")}}
	run := followingOf(ended("done", nil), active, ending)
	shown := []component.Step(nil)

	res, err := run.result(t.Context(), recording(&shown))

	require.NoError(t, err)
	assert.Equal(t, "success", res.Outcome)
	assert.Equal(t, component.Step{Name: "Unpack", State: component.StepDone}, shown[len(shown)-1])
}

func TestFollowing_ARuntimeThatCannotBeRead_IsTheError(
	t *testing.T,
) {
	run := followingOf(ended("done", nil))
	run.read = func(context.Context, string) (apidto.ArrowRuntimeDTO, error) {
		return apidto.ArrowRuntimeDTO{}, assert.AnError
	}

	last := lastOf(run.stream(t.Context()))

	assert.Equal(t, flow.Event[output.Run]{Kind: flow.EventFailed, Err: assert.AnError}, last)
}

func TestFollowing_AFailureOfTheJobOrOfTheRun(
	t *testing.T,
) {
	downloadFailed := &download.FailureDTO{Code: "download_failed", Message: "no answer"}
	releaseMoved := &download.FailureDTO{Code: "release_moved", Message: "the release changed"}
	stepFailed := &download.FailureDTO{Code: "step_failed", Message: "a step failed"}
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
		{"the step of another arrow failed", followingOf(ended("failed", stepFailed)), "install github.com/user/app: a step failed"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			last := lastOf(tc.run.stream(t.Context()))

			require.Equal(t, flow.EventFailed, last.Kind)
			assert.EqualError(t, last.Err, tc.want)
		})
	}
}

func TestFollowing_CoreLeftBeforeTheJobWasConcluded_TheRunSaysHowItWent(
	t *testing.T,
) {
	tests := map[string]struct {
		runs []apidto.ArrowRuntimeDTO
		want string
	}{
		"the run had succeeded": {[]apidto.ArrowRuntimeDTO{{State: "installing"}, returned("success")}, ""},
		"the run had failed":    {[]apidto.ArrowRuntimeDTO{returned("failed")}, "install github.com/user/app: the download list closed"},
		"the run hadn't ended":  {[]apidto.ArrowRuntimeDTO{{State: "installing"}}, "install github.com/user/app: the download list closed"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			run := followingOf(download.JobDTO{ID: "a", Stage: "installing"})
			run.events = closedAfter(tc.runs...)

			last := lastOf(run.stream(t.Context()))

			assert.Equal(t, tc.want == "", last.Kind == flow.EventDone)
			assert.Equal(t, tc.want, textOf(last.Err))
		})
	}
}

func TestFollowing_OnlyTheJobListClosed_TheRunSaysNothingAboutTheJob(
	t *testing.T,
) {
	tests := map[string][]apidto.ArrowRuntimeDTO{
		"nothing runs":                nil,
		"the run runs":                {{State: "installing"}},
		"the run ended, Core goes on": {returned("success")},
	}
	for name, runs := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			checkOnlyTheJobListClosed(t, runs)
		})
	}
}

func checkOnlyTheJobListClosed(
	t *testing.T,
	runs []apidto.ArrowRuntimeDTO,
) {
	t.Helper()
	synctest.Test(t, func(
		t *testing.T,
	) {
		run := followingOf(download.JobDTO{ID: "a", Stage: "installing"})
		run.events = eventsOf(runs...)

		last := lastOf(run.stream(t.Context()))

		assert.Equal(t, "install github.com/user/app: the download list closed", textOf(last.Err))
	})
}

func closedAfter(
	runs ...apidto.ArrowRuntimeDTO,
) <-chan apidto.ArrowRuntimeDTO {
	events := make(chan apidto.ArrowRuntimeDTO, len(runs))
	defer close(events)
	for _, run := range runs {
		events <- run
	}
	return events
}

func textOf(
	err error,
) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestFollowing_AMethodBesideTheArrow_ShowsItsOwnSteps(
	t *testing.T,
) {
	saving := func(status string) []apidto.StepProgressDTO {
		return []apidto.StepProgressDTO{{Status: status, Title: "Saving the world"}}
	}
	arrow := &apidto.RunRecordDTO{Method: "_execute", Steps: []apidto.StepProgressDTO{{Status: "running", Title: "Serving"}}}
	beside := apidto.ArrowRuntimeDTO{
		State: "running", ActiveRun: arrow, SideRun: &apidto.RunRecordDTO{Method: "backup", Steps: saving("running")},
	}
	over := apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow, LastSideReturn: &apidto.ReturnDTO{
		ExecutionID: "side-1", Method: "backup", Outcome: "failed", Steps: saving("failed"),
	}}
	run := followingOf(download.JobDTO{}, apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow}, beside, beside, over)
	run.op, run.method, run.job = "backup", "backup", followedJob{}

	got := []flow.Event[output.Run]{}
	for event := range run.stream(t.Context()) {
		got = append(got, event)
	}

	require.Len(t, got, 2)
	assert.Equal(t, flow.Event[output.Run]{Kind: flow.EventStep, Name: "Saving the world", State: component.StepRunning}, got[0])
	assert.Equal(t, flow.EventFailed, got[1].Kind)
	assert.EqualError(t, got[1].Err, `backup github.com/user/app: failed at step 1/1 "Saving the world" (state running)`)
}
