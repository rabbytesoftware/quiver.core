package runtime

import (
	"context"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type watching struct {
	seen   output.Watch
	state  string
	steps  progress.StepChanges
	stages map[string]string
	events <-chan apidto.ArrowRuntimeDTO
	queues <-chan download.QueueEventDTO
}

func newWatching(
	ns string,
	events <-chan apidto.ArrowRuntimeDTO,
	queues <-chan download.QueueEventDTO,
) *watching {
	return &watching{
		seen:   output.Watch{Subject: ns, Events: []apidto.ArrowRuntimeDTO{}, Jobs: []download.JobDTO{}},
		steps:  progress.StepChanges{},
		stages: map[string]string{},
		events: events,
		queues: queues,
	}
}

func (w *watching) stream(
	ctx context.Context,
) <-chan flow.Event[output.Watch] {
	out := make(chan flow.Event[output.Watch])

	go func() {
		defer close(out)
		w.watch(progress.ShowOn(ctx, out))
		progress.Send(ctx, out, flow.Event[output.Watch]{Kind: flow.EventDone, Final: &w.seen})
	}()

	return out
}

func (w *watching) watch(
	show progress.Show,
) {
	for w.next(show) {
	}
}

func (w *watching) next(
	show progress.Show,
) bool {
	select {
	case event, open := <-w.events:
		w.onRuntime(event, show)
		return open
	case event, open := <-w.queues:
		w.onEvent(event, open, show)
		return true
	}
}

func (w *watching) onRuntime(
	event apidto.ArrowRuntimeDTO,
	show progress.Show,
) {
	if event.State == "" {
		return
	}
	w.seen.Events = append(w.seen.Events, event)
	if event.State != w.state {
		w.state = event.State
		show(event.State, component.StepDone)
	}
	w.steps.ReportRun(event.ActiveRun, show)
}

func (w *watching) onEvent(
	event download.QueueEventDTO,
	open bool,
	show progress.Show,
) {
	if !open {
		w.queues = nil
		return
	}
	w.onQueue(event.Jobs, show)
}

func (w *watching) onQueue(
	jobs []download.JobDTO,
	show progress.Show,
) {
	for _, job := range jobs {
		if !w.isNews(job) {
			continue
		}
		w.stages[job.ID] = job.Stage
		w.seen.Jobs = append(w.seen.Jobs, job)
		showJob(job, show)
	}
}

func (w *watching) isNews(
	job download.JobDTO,
) bool {
	if !domain.Namespace(job.Namespace).IsSelectedBy(w.seen.Subject) {
		return false
	}
	before, followed := w.stages[job.ID]
	if !followed {
		return job.FinishedAt == nil
	}
	return before != job.Stage
}

func showJob(
	job download.JobDTO,
	show progress.Show,
) {
	switch downloadjob.Stage(job.Stage) {
	case downloadjob.StageQueued, downloadjob.StageDownloading, downloadjob.StageCancelled:
		show(job.Stage, component.StepDone)
	case downloadjob.StageFailed:
		show(job.Stage+": "+job.Failure.Message, component.StepFailed)
	case downloadjob.StageInstalling, downloadjob.StageDone:
	}
}
