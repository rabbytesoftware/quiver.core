package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

const subject = "install github.com/user/app"

func recording(
	shown *[]component.Step,
) progress.Show {
	return func(
		name string,
		state component.StepState,
	) {
		*shown = append(*shown, component.Step{Name: name, State: state})
	}
}

func waitingAt(
	stage string,
	position int,
) download.JobDTO {
	return download.JobDTO{ID: "a", Stage: stage, Position: &position}
}

func ended(
	stage string,
	failure *download.FailureDTO,
) download.JobDTO {
	return download.JobDTO{ID: "a", TargetRef: "v2", Stage: stage, Failure: failure, FinishedAt: new(time.Time{})}
}

func queuesOf(
	jobs ...download.JobDTO,
) <-chan download.QueueEventDTO {
	queues := make(chan download.QueueEventDTO, len(jobs)+1)
	queues <- download.QueueEventDTO{Event: "progress"}
	for _, job := range jobs {
		queues <- download.QueueEventDTO{Event: download.QueueEvent, QueueDTO: download.QueueDTO{Jobs: []download.JobDTO{job}}}
	}
	close(queues)
	return queues
}

type followCase struct {
	name  string
	jobs  []download.JobDTO
	shown []component.Step
	want  error
}

func TestUntilItEnds_ShowsEveryStage(
	t *testing.T,
) {
	testCases := []followCase{
		{
			"done after its turn",
			[]download.JobDTO{
				waitingAt("queued", 1), waitingAt("queued", 1), waitingAt("queued", 0),
				waitingAt("downloading", 0),
				{ID: "a", Stage: "installing"},
				ended("done", nil),
			},
			[]component.Step{
				{Name: waitStep, State: component.StepRunning},
				{Name: waitStep, State: component.StepDone},
				{Name: downloadStep, State: component.StepRunning},
				{Name: downloadStep, State: component.StepDone},
			},
			nil,
		},
		{
			"a failed download",
			[]download.JobDTO{waitingAt("downloading", 0), ended("failed", &download.FailureDTO{Code: "download_failed", Message: "no answer"})},
			[]component.Step{{Name: downloadStep, State: component.StepRunning}, {Name: downloadStep, State: component.StepFailed}},
			jobError{subject: subject, message: "no answer"},
		},
		{
			"cancelled while it waited",
			[]download.JobDTO{waitingAt("queued", 1), ended("cancelled", nil)},
			[]component.Step{{Name: waitStep, State: component.StepRunning}, {Name: waitStep, State: component.StepCancelled}},
			jobError{subject: subject, message: "cancelled"},
		},
		{
			"done before anybody saw it install",
			[]download.JobDTO{waitingAt("downloading", 0), ended("done", nil)},
			[]component.Step{{Name: downloadStep, State: component.StepRunning}, {Name: downloadStep, State: component.StepDone}},
			nil,
		},
		{"a failed step is the run's to tell", []download.JobDTO{ended("failed", &download.FailureDTO{Code: "step_failed"})}, nil, nil},
		{"cancelled", []download.JobDTO{ended("cancelled", nil)}, nil, jobError{subject: subject, message: "cancelled"}},
		{"not listed", []download.JobDTO{{ID: "b"}}, nil, jobError{subject: subject, message: "no longer in the download list"}},
		{"the stream closed", nil, nil, jobError{subject: subject, message: "the download list closed"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkFollow(t, tc) })
	}
}

func checkFollow(
	t *testing.T,
	tc followCase,
) {
	var shown []component.Step
	job := followedJob{id: "a", subject: subject, queues: queuesOf(tc.jobs...)}

	_, err := job.untilItEnds(t.Context(), recording(&shown))

	assert.Equal(t, tc.want, err)
	assert.Equal(t, tc.shown, shown)
}

func TestUntilItEnds_StopsWithItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := followedJob{id: "a", queues: make(chan download.QueueEventDTO)}.untilItEnds(ctx, nil)

	assert.ErrorIs(t, err, context.Canceled)
}
