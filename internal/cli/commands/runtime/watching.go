package runtime

import (
	"context"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type watching struct {
	seen   output.Watch
	state  string
	steps  stepChanges
	stages map[string]string
	events <-chan apidto.ArrowRuntimeDTO
	queues <-chan download.QueueEventDTO
}

func newWatching(
	ns string,
) *watching {
	return &watching{
		seen:   output.Watch{Subject: ns, Events: []apidto.ArrowRuntimeDTO{}, Jobs: []download.JobDTO{}},
		steps:  stepChanges{},
		stages: map[string]string{},
	}
}

func (w *watching) stream(
	ctx context.Context,
	events <-chan apidto.ArrowRuntimeDTO,
	queues <-chan download.QueueEventDTO,
) <-chan flow.Event[output.Watch] {
	w.events, w.queues = events, queues
	out := make(chan flow.Event[output.Watch])

	go func() {
		defer close(out)
		w.watch(showOn(ctx, out))
		send(ctx, out, flow.Event[output.Watch]{Kind: flow.EventDone, Final: &w.seen})
	}()

	return out
}

func (w *watching) watch(
	show show,
) {
	for w.next(show) {
	}
}

func (w *watching) next(
	show show,
) bool {
	select {
	case evt, open := <-w.events:
		w.onRuntime(evt, show)
		return open
	case event := <-w.queues:
		w.onEvent(event, show)
		return true
	}
}

func (w *watching) onRuntime(
	evt apidto.ArrowRuntimeDTO,
	show show,
) {
	if evt.State == "" {
		return
	}
	w.seen.Events = append(w.seen.Events, evt)
	if evt.State != w.state {
		w.state = evt.State
		show(evt.State, component.StepDone)
	}
	w.steps.report(evt.ActiveRun, show)
}

func (w *watching) onEvent(
	event download.QueueEventDTO,
	show show,
) {
	if event.Event == "" {
		w.queues = nil
		return
	}
	w.onQueue(event.Jobs, show)
}

func (w *watching) onQueue(
	jobs []download.JobDTO,
	show show,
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
	if !apiws.NamespaceMatch(w.seen.Subject, job.Namespace) {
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
	show show,
) {
	switch downloadjob.Stage(job.Stage) {
	case downloadjob.StageQueued, downloadjob.StageDownloading, downloadjob.StageCancelled:
		show(job.Stage, component.StepDone)
	case downloadjob.StageFailed:
		show(job.Stage+": "+job.Failure.Message, component.StepFailed)
	case downloadjob.StageInstalling, downloadjob.StageDone:
	}
}
