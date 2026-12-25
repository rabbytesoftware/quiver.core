package runtime

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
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
		job:   followedJob{id: "a", subject: subject, queues: queuesOf(job)},
		read:  func(context.Context, string) (apidto.ArrowRuntimeDTO, error) { return latest, nil },
		arrow: (&returningCore{version: "v2"}).GetArrow,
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
		Steps: []apidto.StepProgressDTO{}, At: last.Final.At, Version: last.Final.Version,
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

type returningCore struct {
	isSilent   bool
	queue      <-chan download.QueueEventDTO
	version    string
	versionErr error
	pauses     int
}

func (r *returningCore) Health(
	context.Context,
) error {
	if r.isSilent {
		return assert.AnError
	}
	return nil
}

func (r *returningCore) SubscribeDownloads(
	context.Context,
) (<-chan download.QueueEventDTO, error) {
	return r.queue, nil
}

func (r *returningCore) GetArrow(
	context.Context,
	string,
) (apidto.ArrowDetailDTO, error) {
	return apidto.ArrowDetailDTO{ResolvedRef: r.version}, r.versionErr
}

func (r *returningCore) pause(
	context.Context,
	time.Duration,
) bool {
	r.pauses++
	return r.pauses < 10
}

type lossCase struct {
	core    *returningCore
	runtime error
	want    output.Run
	err     string
}

func TestFollowing_ASwitch_IsAtTheVersionOfTheNameItHasNow(
	t *testing.T,
) {
	const stable, nightly = "github.com/user/app@stable", "github.com/user/app@nightly"
	failed := &download.FailureDTO{Code: "download_failed", Message: "no answer"}
	tests := map[string]struct {
		job  download.JobDTO
		want string
		err  string
	}{
		"it is done":                {switchJob(ended("done", nil), stable, nightly), nightly, ""},
		"it has failed":             {switchJob(ended("failed", failed), stable, nightly), stable, "install github.com/user/app: no answer; " + stable + " is at v2"},
		"it was cancelled":          {switchJob(ended("cancelled", nil), stable, nightly), stable, "install github.com/user/app: cancelled; " + stable + " is at v2"},
		"core's own, by its update": {switchJob(ended("done", nil), nightly, ""), nightly, ""},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			core, asked := &returningCore{queue: queuesOf(tc.job)}, ""
			run := lossCase{core: core}.following()
			run.arrow = versionOf(&asked)

			last := lastOf(run.stream(t.Context()))

			assert.Equal(t, tc.err, textOf(last.Err))
			assert.Equal(t, tc.want, asked)
		})
	}
}

func switchJob(
	job download.JobDTO,
	from string,
	to string,
) download.JobDTO {
	job.Namespace, job.SwitchTo = from, to
	return job
}

func versionOf(
	asked *string,
) func(
	ctx context.Context,
	ns string,
) (apidto.ArrowDetailDTO, error) {
	return func(
		_ context.Context,
		ns string,
	) (apidto.ArrowDetailDTO, error) {
		*asked = ns
		return apidto.ArrowDetailDTO{ResolvedRef: "v2"}, nil
	}
}

func TestFollowing_TheListCloses_CoreIsAskedAgain(
	t *testing.T,
) {
	failed := &download.FailureDTO{Code: "download_failed", Message: "no answer"}
	tests := map[string]lossCase{
		"it answers with its version": {
			&returningCore{queue: queuesOf(ended("done", nil)), version: "v2"}, nil,
			output.Run{Outcome: "success", Version: "v2"},
			"",
		},
		"the row is at another version": {
			&returningCore{queue: queuesOf(ended("done", nil)), version: "v1"}, nil,
			output.Run{},
			"install github.com/user/app: the job is done, but github.com/user/app is at v1 and not at v2",
		},
		"the job has failed": {
			&returningCore{queue: queuesOf(ended("failed", failed)), version: "v1"}, nil,
			output.Run{},
			"install github.com/user/app: no answer; github.com/user/app is at v1",
		},
		"the job has failed, and nobody knows more": {
			&returningCore{queue: queuesOf(ended("failed", failed)), versionErr: assert.AnError}, nil,
			output.Run{},
			"install github.com/user/app: no answer\nwhich version github.com/user/app is at: " + assert.AnError.Error(),
		},
		"it doesn't answer": {
			&returningCore{isSilent: true}, nil,
			output.Run{},
			"install github.com/user/app: the connection to Core was lost: how it went is unknown, and it may have gone on",
		},
		"the runtime can't be read": {
			&returningCore{queue: queuesOf(ended("done", nil))}, assert.AnError, output.Run{}, assert.AnError.Error(),
		},
		"its version can't be read": {
			&returningCore{queue: queuesOf(ended("done", nil)), versionErr: assert.AnError}, nil, output.Run{Outcome: "success"}, "",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			last := lastOf(tc.following().stream(t.Context()))

			assert.Equal(t, tc.err, textOf(last.Err))
			assert.Equal(t, tc.want, outcomeOf(last.Final))
		})
	}
}

func (l lossCase) following() following {
	run := followingOf(download.JobDTO{}, returned("success"))
	run.job.queues, run.core, run.arrow, run.pause = queuesOf(), l.core, l.core.GetArrow, l.core.pause
	run.read = func(
		context.Context,
		string,
	) (apidto.ArrowRuntimeDTO, error) {
		return returned("success"), l.runtime
	}
	return run
}

func TestFollowing_TheRowIsAtAnotherVersion_IsAnError(
	t *testing.T,
) {
	run := followingOf(ended("done", nil), returned("success"))
	run.arrow = (&returningCore{version: "v1"}).GetArrow

	last := lastOf(run.stream(t.Context()))

	require.EqualError(t, last.Err, "install github.com/user/app: the job is done, but github.com/user/app is at v1 and not at v2")
}

func TestFollowing_ARowThatNamesNoVersion_IsNoError(
	t *testing.T,
) {
	run := followingOf(ended("done", nil), returned("success"))
	run.arrow = (&returningCore{}).GetArrow

	last := lastOf(run.stream(t.Context()))

	require.NoError(t, last.Err)
	assert.Equal(t, output.Run{Outcome: "success"}, outcomeOf(last.Final))
}

func TestFollowing_CoreLeavesOnceTheJobIsDone_IsAskedAgain(
	t *testing.T,
) {
	for name, gone := range map[string]error{
		"nobody listens":  &client.ConnError{Err: assert.AnError},
		"the next starts": &client.APIError{Status: http.StatusServiceUnavailable},
	} {
		t.Run(name, func(
			t *testing.T,
		) {
			core := &returningCore{queue: queuesOf(ended("done", nil)), version: "v2"}
			run := followingOf(ended("done", nil), returned("success"))
			run.core, run.pause, run.arrow = core, core.pause, core.goneUntilThePause(gone)

			last := lastOf(run.stream(t.Context()))

			require.NoError(t, last.Err)
			assert.Equal(t, output.Run{Outcome: "success", Version: "v2"}, outcomeOf(last.Final))
		})
	}
}

func (r *returningCore) goneUntilThePause(
	gone error,
) func(
	ctx context.Context,
	ns string,
) (apidto.ArrowDetailDTO, error) {
	return func(
		ctx context.Context,
		ns string,
	) (apidto.ArrowDetailDTO, error) {
		if r.pauses == 0 {
			return apidto.ArrowDetailDTO{}, gone
		}
		return r.GetArrow(ctx, ns)
	}
}

func TestFollowing_ItsVersionCannotBeRead_IsSaidBesideTheSuccess(
	t *testing.T,
) {
	run := followingOf(ended("done", nil), returned("success"))
	run.arrow = (&returningCore{versionErr: assert.AnError}).GetArrow
	shown := []component.Step(nil)

	_, err := run.result(t.Context(), recording(&shown))

	require.NoError(t, err)
	unread := component.Step{Name: "which version github.com/user/app is at: " + assert.AnError.Error(), State: component.StepFailed}
	assert.Equal(t, unread, shown[len(shown)-1])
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
