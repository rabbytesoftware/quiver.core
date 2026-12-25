package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

const watchedNS = "github.com/user/app"

func watchedEvents() []apidto.ArrowRuntimeDTO {
	step := func(status string) *apidto.RunRecordDTO {
		return &apidto.RunRecordDTO{Method: "_install", Steps: []apidto.StepProgressDTO{{Title: "Unpack", Status: status}}}
	}
	return []apidto.ArrowRuntimeDTO{
		{State: "installing", ActiveRun: step("running")},
		{State: "installing", ActiveRun: step("running")},
		{State: "installing", ActiveRun: step("success")},
		{State: "ready"},
	}
}

func TestWatching_EveryStateAndStepIsShownOnce(
	t *testing.T,
) {
	var shown []component.Step
	w := newWatching(watchedNS, nil, nil)

	for _, event := range watchedEvents() {
		w.onRuntime(event, recording(&shown))
	}

	assert.Equal(t, []component.Step{
		{Name: "installing", State: component.StepDone},
		{Name: "Unpack", State: component.StepRunning},
		{Name: "Unpack", State: component.StepDone},
		{Name: "ready", State: component.StepDone},
	}, shown)
	assert.Equal(t, output.Watch{Subject: watchedNS, Events: watchedEvents(), Jobs: []download.JobDTO{}}, w.seen)
}

func TestWatching_FollowsTheJobsOfItsArrow(
	t *testing.T,
) {
	finished := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	jobAt := func(stage string) download.JobDTO {
		return download.JobDTO{ID: "a", Namespace: watchedNS + "@stable", Stage: stage}
	}
	failed := jobAt("failed")
	failed.FinishedAt, failed.Failure = &finished, &download.FailureDTO{Code: "download_failed", Message: "no answer"}
	cancelled := jobAt("cancelled")
	cancelled.FinishedAt = &finished
	testCases := []struct {
		name  string
		jobs  []download.JobDTO
		shown []component.Step
		seen  []download.JobDTO
	}{
		{
			"a failed download",
			[]download.JobDTO{jobAt("queued"), jobAt("downloading"), jobAt("downloading"), failed},
			[]component.Step{
				{Name: "queued", State: component.StepDone},
				{Name: "downloading", State: component.StepDone},
				{Name: "failed: no answer", State: component.StepFailed},
			},
			[]download.JobDTO{jobAt("queued"), jobAt("downloading"), failed},
		},
		{
			"a cancelled one",
			[]download.JobDTO{jobAt("queued"), cancelled},
			[]component.Step{
				{Name: "queued", State: component.StepDone}, {Name: "cancelled", State: component.StepDone},
			},
			[]download.JobDTO{jobAt("queued"), cancelled},
		},
		{"its steps", []download.JobDTO{jobAt("installing")}, nil, []download.JobDTO{jobAt("installing")}},
		{"one that ended before", []download.JobDTO{failed}, nil, []download.JobDTO{}},
		{"another arrow's", []download.JobDTO{{ID: "b", Namespace: "github.com/user/other@v1", Stage: "queued"}}, nil, []download.JobDTO{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var shown []component.Step
			w := newWatching(watchedNS, nil, nil)

			oneByOne(w, tc.jobs, recording(&shown))

			assert.Equal(t, tc.shown, shown)
			assert.Equal(t, tc.seen, w.seen.Jobs)
		})
	}
}

func oneByOne(
	w *watching,
	jobs []download.JobDTO,
	show progress.Show,
) {
	for _, job := range jobs {
		w.onQueue([]download.JobDTO{job}, show)
	}
}

func TestWatching_EndsWithTheRuntimeStreamOnly(
	t *testing.T,
) {
	events, queues := make(chan apidto.ArrowRuntimeDTO), make(chan download.QueueEventDTO)
	stream := newWatching(watchedNS, events, queues).stream(t.Context())

	close(queues)
	events <- apidto.ArrowRuntimeDTO{State: "ready"}
	assert.Equal(t, flow.Event[output.Watch]{Kind: flow.EventStep, Name: "ready", State: component.StepDone}, <-stream)
	close(events)

	assert.Equal(t, flow.Event[output.Watch]{Kind: flow.EventDone, Final: &output.Watch{
		Subject: watchedNS, Events: []apidto.ArrowRuntimeDTO{{State: "ready"}}, Jobs: []download.JobDTO{},
	}}, <-stream)
	_, open := <-stream
	assert.False(t, open)
}
