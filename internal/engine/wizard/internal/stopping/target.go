package stopping

import (
	"cmp"
	"context"
	"errors"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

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
	patience = cmp.Or(patience, models.SignalPatience)
	bound, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	err := t.program.Signal(bound, kind)
	if errors.Is(err, runtime.ErrNotRunning) {
		return nil
	}
	if errors.Is(err, runtime.ErrStillRunning) {
		t.waited, t.verdict = true, err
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
		return t.await(ctx, models.SignalPatience)
	}
	t.program.Look()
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
	t.verdict = t.program.AwaitEnd(ctx, patience)
	return t.verdict
}
