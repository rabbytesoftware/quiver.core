package runtime

import (
	"cmp"
	"context"
	"sync"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/reconnection"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

type following struct {
	ns       string
	op       string
	method   string
	events   <-chan apidto.ArrowRuntimeDTO
	previous apidto.ArrowRuntimeDTO
	job      followedJob
	core     reconnection.Core
	read     func(
		ctx context.Context,
		ns string,
	) (apidto.ArrowRuntimeDTO, error)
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
	ended, err := f.followJob(ctx, steps, show)
	if f.job.hasLost(err) {
		return f.resultOfReturned(ctx, steps, show)
	}
	if err != nil {
		return lifecycle.Result{}, err
	}
	res, err := f.jobResult(ctx, ended)
	steps.Report(res.Steps, show)
	return res, err
}

func (f following) resultOfReturned(
	ctx context.Context,
	steps progress.StepChanges,
	show progress.Show,
) (lifecycle.Result, error) {
	again := reconnection.New(f.core, f.job.subject, f.ns, f.job.following(show), f.job.hasLost, show)
	ended, err := again.UntilItEnds(ctx)
	if err != nil {
		return lifecycle.Result{}, err
	}
	res, err := f.jobResult(ctx, ended)
	steps.Report(res.Steps, show)
	if err != nil {
		return lifecycle.Result{}, err
	}
	res.Version, err = again.Version(ctx, f.nameAfter(ended))
	if err != nil {
		show(err.Error(), component.StepFailed)
	}
	return res, nil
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
) (download.JobDTO, error) {
	showing, stop := context.WithCancel(ctx)
	shown := sync.WaitGroup{}
	defer shown.Wait()
	defer stop()

	shown.Go(func() { f.showSteps(showing, steps, show) })
	return f.job.untilItEnds(ctx, show)
}

func (f following) showSteps(
	ctx context.Context,
	steps progress.StepChanges,
	show progress.Show,
) {
	event, open := progress.Receive(ctx, f.events)
	for open {
		steps.ReportRun(lifecycle.RunOf(event, f.method), show)
		event, open = progress.Receive(ctx, f.events)
	}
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
