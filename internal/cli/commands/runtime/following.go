package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/reconnection"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

type following struct {
	ns       string
	op       string
	events   <-chan apidto.ArrowRuntimeDTO
	previous apidto.ArrowRuntimeDTO
	job      followedJob
	core     reconnection.Core
	arrow    func(
		ctx context.Context,
		ns string,
	) (apidto.ArrowDetailDTO, error)
	pause func(
		ctx context.Context,
		length time.Duration,
	) bool
	read readRuntime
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
	res, err := f.resultOfJob(ctx, steps, show)
	if !f.hasLostCore(ctx, err) {
		return res, err
	}
	again := reconnection.New(f.core, f.job.subject, f.followAgain(show), f.job.hasLost, f.pause, show)
	ended, err := again.UntilItEnds(ctx)
	if err != nil {
		return lifecycle.Result{}, err
	}
	return f.conclusion(ctx, ended, steps, show)
}

func (f following) resultOfJob(
	ctx context.Context,
	steps stepChanges,
	show show,
) (lifecycle.Result, error) {
	ended, err := f.followJob(ctx, steps, show)
	if err != nil {
		return lifecycle.Result{}, err
	}
	return f.conclusion(ctx, ended, steps, show)
}

func (f following) hasLostCore(
	ctx context.Context,
	err error,
) bool {
	return ctx.Err() == nil && (f.job.hasLost(err) || isUnanswered(err))
}

func isUnanswered(
	err error,
) bool {
	_, isUnreached := errors.AsType[*client.ConnError](err)
	refused, isRefused := errors.AsType[*client.APIError](err)
	return isUnreached || (isRefused && refused.Status == http.StatusServiceUnavailable)
}

func (f following) followAgain(
	show show,
) func(
	ctx context.Context,
	queues <-chan download.QueueEventDTO,
) (download.JobDTO, error) {
	return func(
		ctx context.Context,
		queues <-chan download.QueueEventDTO,
	) (download.JobDTO, error) {
		job := f.job
		job.queues = queues
		ended, err := job.untilItEnds(ctx, show)
		if err == nil || ctx.Err() != nil || job.hasLost(err) {
			return ended, err
		}
		return ended, f.withVersion(ctx, err)
	}
}

func (f following) withVersion(
	ctx context.Context,
	failure error,
) error {
	version, err := f.version(ctx, f.ns)
	if err != nil {
		return errors.Join(failure, err)
	}
	return fmt.Errorf("%w; %s is at %s", failure, f.ns, version)
}

func (f following) conclusion(
	ctx context.Context,
	job download.JobDTO,
	steps stepChanges,
	show show,
) (lifecycle.Result, error) {
	res, err := f.jobResult(ctx, job)
	steps.report(res.Steps, show)
	if err != nil || res.Outcome != output.OutcomeSuccess {
		return res, err
	}
	ns := cmp.Or(job.Namespace, f.ns)
	version, err := f.version(ctx, ns)
	if isUnanswered(err) {
		return lifecycle.Result{}, err
	}
	if err != nil {
		show(err.Error(), component.StepFailed)
		return res, nil
	}
	namesAnother := version != "" && version != job.TargetRef
	if namesAnother {
		return lifecycle.Result{}, jobError{subject: f.job.subject, message: "the job is done, but " + ns + " is at " + version + " and not at " + job.TargetRef}
	}
	res.Version = version
	return res, nil
}

func (f following) version(
	ctx context.Context,
	ns string,
) (string, error) {
	arrow, err := f.arrow(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("which version %s is at: %w", ns, err)
	}
	return arrow.ResolvedRef, nil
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
	steps stepChanges,
	show show,
) {
	event, open := receive(ctx, f.events)
	for open {
		steps.reportRun(lifecycle.RunOf(event, f.op), show)
		event, open = receive(ctx, f.events)
	}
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
