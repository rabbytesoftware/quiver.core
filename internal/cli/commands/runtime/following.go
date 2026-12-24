package runtime

import (
	"context"
	"errors"
	"sync"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

type following struct {
	ns       string
	op       string
	events   <-chan apidto.ArrowRuntimeDTO
	previous *apidto.ReturnDTO
	job      followedJob
}

func (f following) stream(
	ctx context.Context,
) <-chan flow.Event[output.Run] {
	out := make(chan flow.Event[output.Run])

	go func() {
		defer close(out)
		send(ctx, out, f.outcome(ctx, out))
	}()

	return out
}

func (f following) outcome(
	ctx context.Context,
	out chan<- flow.Event[output.Run],
) flow.Event[output.Run] {
	waiting, giveUp := context.WithCancelCause(ctx)
	var follower sync.WaitGroup
	defer follower.Wait()
	defer giveUp(nil)

	show := func(name string, state component.StepState) {
		send(waiting, out, flow.Event[output.Run]{Kind: flow.EventStep, Name: name, State: state})
	}
	ended := make(chan error, 1)
	follower.Go(func() {
		err := f.job.follow(waiting, show)
		if err != nil {
			giveUp(err)
		}
		ended <- err
	})

	steps := stepChanges{}
	res, err := lifecycle.Wait(waiting, f.events, f.op, f.previous, func(evt apidto.ArrowRuntimeDTO) {
		steps.report(evt.ActiveRun, show)
	})
	if err != nil {
		return flow.Event[output.Run]{Kind: flow.EventFailed, Err: jobFailure(waiting, err)}
	}
	run := runFrom(res, f.ns, f.op)
	if !run.OK() {
		return flow.Event[output.Run]{Kind: flow.EventFailed, Err: runError{run: run}}
	}
	if err := <-ended; err != nil {
		return flow.Event[output.Run]{Kind: flow.EventFailed, Err: err}
	}
	return flow.Event[output.Run]{Kind: flow.EventDone, Final: &run}
}

func jobFailure(
	ctx context.Context,
	err error,
) error {
	ended, ok := errors.AsType[jobError](context.Cause(ctx))
	if !ok {
		return err
	}
	return ended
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
