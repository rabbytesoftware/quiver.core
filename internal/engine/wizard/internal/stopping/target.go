package stopping

import (
	"cmp"
	"context"
	"errors"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

const defaultPatience = 30 * time.Second

type target struct {
	program runtime.Program
	verdict error
	waited  bool
}

func (t *target) Signal(
	ctx context.Context,
	kind domainstep.SignalKind,
	patience time.Duration,
) error {
	err := t.program.Signal(kind)
	if errors.Is(err, runtime.ErrNotRunning) {
		return nil
	}
	if err != nil {
		return err
	}
	return t.await(ctx, patience)
}

func (t *target) settle(
	ctx context.Context,
) error {
	if !t.waited {
		return t.await(ctx, defaultPatience)
	}
	if t.program.Left() == nil {
		return nil
	}
	return t.verdict
}

func (t *target) await(
	ctx context.Context,
	patience time.Duration,
) error {
	t.waited = true
	t.verdict = t.program.AwaitEnd(ctx, cmp.Or(patience, defaultPatience))
	return t.verdict
}
