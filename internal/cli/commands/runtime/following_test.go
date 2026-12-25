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
) func(
	ctx context.Context,
	ns string,
) (apidto.ArrowRuntimeDTO, error) {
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

type fakeReturningCore struct {
	isSilent   bool
	queue      <-chan download.QueueEventDTO
	version    string
	versionErr error
	arrow      string
}

func (f *fakeReturningCore) Health(
	context.Context,
) error {
	if f.isSilent {
		return assert.AnError
	}
	return nil
}

func (f *fakeReturningCore) SubscribeDownloads(
	context.Context,
) (<-chan download.QueueEventDTO, error) {
	return f.queue, nil
}

func (f *fakeReturningCore) GetArrow(
	_ context.Context,
	arrow string,
) (apidto.ArrowDetailDTO, error) {
	f.arrow = arrow
	return apidto.ArrowDetailDTO{ResolvedRef: f.version}, f.versionErr
}

func TestFollowing_ASwitchWhoseListCloses_IsAtTheVersionOfItsNewName(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		job := ended("done", nil)
		job.SwitchTo = "github.com/user/app@nightly"
		core := &fakeReturningCore{queue: queuesOf(job), version: "v2"}
		run := followingOf(download.JobDTO{}, returned("success"))
		run.job.queues, run.core = queuesOf(), core

		last := lastOf(run.stream(t.Context()))

		require.NoError(t, last.Err)
		assert.Equal(t, "github.com/user/app@nightly", core.arrow)
	})
}

func TestFollowing_TheListCloses_CoreIsAskedAgain(
	t *testing.T,
) {
	tests := map[string]struct {
		core *fakeReturningCore
		read error
		want output.Run
		err  string
	}{
		"it answers with its version": {
			&fakeReturningCore{queue: queuesOf(ended("done", nil)), version: "v2"}, nil,
			output.Run{Outcome: "success", Version: "v2"},
			"",
		},
		"it doesn't answer":         {&fakeReturningCore{isSilent: true}, nil, output.Run{}, "install github.com/user/app: the connection to Core was lost: how it went is unknown, and it may have gone on"},
		"the runtime can't be read": {&fakeReturningCore{queue: queuesOf(ended("done", nil))}, assert.AnError, output.Run{}, assert.AnError.Error()},
		"its version can't be read": {
			&fakeReturningCore{queue: queuesOf(ended("done", nil)), versionErr: assert.AnError}, nil,
			output.Run{Outcome: "success"},
			"",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			last := lastAfterALoss(t, tc.core, tc.read)

			assert.Equal(t, tc.err, textOf(last.Err))
			assert.Equal(t, tc.want, outcomeOf(last.Final))
		})
	}
}

func TestFollowing_ItsVersionCannotBeRead_IsSaidBesideTheSuccess(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		run := followingOf(download.JobDTO{}, returned("success"))
		run.job.queues = queuesOf()
		run.core = &fakeReturningCore{queue: queuesOf(ended("done", nil)), versionErr: assert.AnError}
		shown := []component.Step(nil)

		_, err := run.result(t.Context(), recording(&shown))

		require.NoError(t, err)
		unread := component.Step{Name: "which version github.com/user/app is at: " + assert.AnError.Error(), State: component.StepFailed}
		assert.Equal(t, unread, shown[len(shown)-1])
	})
}

func lastAfterALoss(
	t *testing.T,
	core *fakeReturningCore,
	unread error,
) (last flow.Event[output.Run]) {
	t.Helper()
	synctest.Test(t, func(
		t *testing.T,
	) {
		run := followingOf(download.JobDTO{}, returned("success"))
		run.job.queues, run.core = queuesOf(), core
		run.read = func(
			context.Context,
			string,
		) (apidto.ArrowRuntimeDTO, error) {
			return returned("success"), unread
		}
		last = lastOf(run.stream(t.Context()))
	})
	return last
}

func outcomeOf(
	run *output.Run,
) output.Run {
	if run == nil {
		return output.Run{}
	}
	return output.Run{Outcome: run.Outcome, Version: run.Version}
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
