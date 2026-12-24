package runtime

import (
	"context"
	"errors"
	"time"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

const coreLeavesWithin = 5 * time.Second

type following struct {
	ns       string
	op       string
	events   <-chan apidto.ArrowRuntimeDTO
	previous apidto.ArrowRuntimeDTO
	job      followedJob
	read     readRuntime
}

func (f following) stream(
	ctx context.Context,
) <-chan flow.Event[output.Run] {
	out := make(chan flow.Event[output.Run])

	go func() {
		defer close(out)
		send(ctx, out, f.outcome(ctx, showOn(ctx, out)))
	}()

	return out
}

func (f following) outcome(
	ctx context.Context,
	show show,
) flow.Event[output.Run] {
	res, err := f.result(ctx, show)
	if err != nil {
		return flow.Event[output.Run]{Kind: flow.EventFailed, Err: err}
	}
	run := runFrom(res, f.ns, f.op)
	if !run.OK() {
		return flow.Event[output.Run]{Kind: flow.EventFailed, Err: runError{run: run}}
	}
	return flow.Event[output.Run]{Kind: flow.EventDone, Final: &run}
}

func (f following) result(
	ctx context.Context,
	show show,
) (lifecycle.Result, error) {
	steps := stepChanges{}
	if f.job.id == "" {
		return f.runResult(ctx, steps, show)
	}
	ended, run, err := f.followJob(ctx, steps, show)
	if f.wasHandedOver(run, err) {
		steps.report(run.Steps, show)
		return run, nil
	}
	if err != nil {
		return lifecycle.Result{}, err
	}
	res, err := f.jobResult(ctx, ended)
	steps.report(res.Steps, show)
	return res, err
}

func (f following) wasHandedOver(
	run lifecycle.Result,
	err error,
) bool {
	return f.hasListClosed(err) && run.Outcome == output.OutcomeSuccess
}

func (f following) hasListClosed(
	err error,
) bool {
	lost, isLost := errors.AsType[jobError](err)
	return isLost && lost.message == listClosed
}

func (f following) runResult(
	ctx context.Context,
	steps stepChanges,
	show show,
) (lifecycle.Result, error) {
	return lifecycle.Wait(ctx, f.events, f.op, f.previous, func(
		event apidto.ArrowRuntimeDTO,
	) {
		steps.reportRun(lifecycle.RunOf(event, f.op), show)
	})
}

func (f following) followJob(
	ctx context.Context,
	steps stepChanges,
	show show,
) (job download.JobDTO, run lifecycle.Result, err error) {
	showing, stop := context.WithCancel(ctx)
	defer stop()
	over := make(chan struct{})
	go func() {
		defer close(over)
		run = f.showSteps(showing, steps, show)
	}()

	job, err = f.job.untilItEnds(ctx, show)
	if f.hasListClosed(err) {
		awaitWithin(over, coreLeavesWithin)
	}
	stop()
	<-over
	return job, run, err
}

func awaitWithin(
	over <-chan struct{},
	limit time.Duration,
) {
	select {
	case <-over:
	case <-time.After(limit):
	}
}

func (f following) showSteps(
	ctx context.Context,
	steps stepChanges,
	show show,
) (run lifecycle.Result) {
	event, open := receive(ctx, f.events)
	for open {
		steps.reportRun(lifecycle.RunOf(event, f.op), show)
		run, _ = lifecycle.ResultOf(event, f.op, f.previous)
		event, open = receive(ctx, f.events)
	}
	if ctx.Err() != nil {
		return lifecycle.Result{}
	}
	return run
}

func (f following) jobResult(
	ctx context.Context,
	job download.JobDTO,
) (lifecycle.Result, error) {
	runtime, err := f.read(ctx, f.ns)
	if err != nil {
		return lifecycle.Result{}, err
	}
	res, ran := lifecycle.ResultOf(runtime, f.op, f.previous)
	if ran {
		return res, nil
	}
	if job.Failure != nil {
		return lifecycle.Result{}, jobError{subject: f.job.subject, message: job.Failure.Message}
	}
	return lifecycle.Result{Outcome: output.OutcomeSuccess, State: runtime.State}, nil
}

func send[T any](
	ctx context.Context,
	out chan<- flow.Event[T],
	event flow.Event[T],
) bool {
	select {
	case out <- event:
		return true
	case <-ctx.Done():
		return false
	}
}
