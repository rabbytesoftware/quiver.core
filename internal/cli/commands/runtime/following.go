package runtime

import (
	"cmp"
	"context"
	"errors"
	"time"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

const coreLeavesWithin = 5 * time.Second

type following struct {
	ns       string
	op       string
	method   string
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
		progress.Send(ctx, out, f.outcome(ctx, progress.ShowOn(ctx, out)))
	}()

	return out
}

func (f following) outcome(
	ctx context.Context,
	show progress.Show,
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
	show progress.Show,
) (lifecycle.Result, error) {
	steps := progress.StepChanges{}
	if f.job.id == "" {
		return f.runResult(ctx, steps, show)
	}
	ended, run, err := f.followJob(ctx, steps, show)
	if f.wasHandedOver(run, err) {
		steps.Report(run.Steps, show)
		return run, nil
	}
	if err != nil {
		return lifecycle.Result{}, err
	}
	res, err := f.jobResult(ctx, ended)
	steps.Report(res.Steps, show)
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
	steps progress.StepChanges,
	show progress.Show,
) (lifecycle.Result, error) {
	return lifecycle.Wait(ctx, f.events, f.method, f.previous, func(
		event apidto.ArrowRuntimeDTO,
	) {
		steps.ReportRun(lifecycle.RunOf(event, f.method), show)
	})
}

func (f following) followJob(
	ctx context.Context,
	steps progress.StepChanges,
	show progress.Show,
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
	steps progress.StepChanges,
	show progress.Show,
) (run lifecycle.Result) {
	event, open := progress.Receive(ctx, f.events)
	for open {
		steps.ReportRun(lifecycle.RunOf(event, f.method), show)
		run, _ = lifecycle.ResultOf(event, f.method, f.previous)
		event, open = progress.Receive(ctx, f.events)
	}
	if ctx.Err() != nil {
		return lifecycle.Result{}
	}
	return run
}

func (f following) nameAfter(
	job download.JobDTO,
) string {
	if job.Failure != nil {
		return f.ns
	}
	return cmp.Or(job.SwitchTo, f.ns)
}

func (f following) jobResult(
	ctx context.Context,
	job download.JobDTO,
) (lifecycle.Result, error) {
	runtime, err := f.read(ctx, f.nameAfter(job))
	if err != nil {
		return lifecycle.Result{}, err
	}
	res, ran := lifecycle.ResultOf(runtime, f.method, f.previous)
	if ran {
		return res, nil
	}
	if job.Failure != nil {
		return lifecycle.Result{}, jobError{subject: f.job.subject, message: job.Failure.Message}
	}
	return lifecycle.Result{Outcome: output.OutcomeSuccess, State: runtime.State}, nil
}
