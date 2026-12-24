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
	out := make(chan flow.Event[output.Watch])

	go func() {
		defer close(out)
		w.watch(events, queues, func(name string, state component.StepState) {
			send(ctx, out, flow.Event[output.Watch]{Kind: flow.EventStep, Name: name, State: state})
		})
		send(ctx, out, flow.Event[output.Watch]{Kind: flow.EventDone, Final: &w.seen})
	}()

	return out
}

func (w *watching) watch(
	events <-chan apidto.ArrowRuntimeDTO,
	queues <-chan download.QueueEventDTO,
	show show,
) {
	for {
		select {
		case evt, open := <-events:
			if !open {
				return
			}
			w.onRuntime(evt, show)
		case queue, open := <-queues:
			if !open {
				queues = nil
			}
			w.onQueue(queue.Jobs, show)
		}
	}
}

func (w *watching) onRuntime(
	evt apidto.ArrowRuntimeDTO,
	show show,
) {
	w.seen.Events = append(w.seen.Events, evt)
	if evt.State != w.state {
		w.state = evt.State
		show(evt.State, component.StepDone)
	}
	w.steps.report(evt.ActiveRun, show)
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
