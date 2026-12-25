package runtime

import (
	"context"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

type translation struct {
	out  chan flow.Event[output.Run]
	op   string
	seen map[int]string
}

func (t *translation) run(
	ctx context.Context,
	events <-chan apidto.ArrowRuntimeDTO,
	ns string,
	previous apidto.ArrowRuntimeDTO,
) {
	defer close(t.out)

	res, err := lifecycle.Wait(ctx, events, t.op, previous, func(
		evt apidto.ArrowRuntimeDTO,
	) {
		t.steps(ctx, evt)
	})
	if err != nil {
		t.out <- flow.Event[output.Run]{Kind: flow.EventFailed, Err: err}
		return
	}

	run := runFrom(res, ns, t.op)
	if !run.OK() {
		t.out <- flow.Event[output.Run]{Kind: flow.EventFailed, Err: runError{run: run}}
		return
	}
	t.out <- flow.Event[output.Run]{Kind: flow.EventDone, Final: &run}
}

func (t *translation) steps(
	ctx context.Context,
	evt apidto.ArrowRuntimeDTO,
) {
	run := lifecycle.RunOf(evt, t.op)
	if run == nil {
		return
	}
	for _, step := range run.Steps {
		t.step(ctx, step)
	}
}

func (t *translation) step(
	ctx context.Context,
	step apidto.StepProgressDTO,
) {
	if t.seen[step.Index] == step.Status {
		return
	}
	t.seen[step.Index] = step.Status

	select {
	case t.out <- flow.Event[output.Run]{
		Kind:  flow.EventStep,
		Name:  lifecycle.StepTitle(step),
		State: stepState(step.Status),
	}:
	case <-ctx.Done():
	}
}
