package process

import (
	"context"
	"fmt"
	"maps"
	"slices"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type trackedProgram struct {
	pid    int
	starts map[int]string
}

func (p *trackedProgram) Signal(
	ctx context.Context,
	kind domainstep.SignalKind,
) error {
	if err := p.requireAlive(ctx); err != nil {
		return fmt.Errorf("signal program: %w", err)
	}
	return signalPID(ctx, p.pid, kind)
}

func (p *trackedProgram) requireAlive(
	ctx context.Context,
) error {
	alive, err := p.IsAlive(ctx)
	if err != nil {
		return err
	}
	if !alive {
		return fmt.Errorf("pid %d: %w", p.pid, models.ErrProgramGone)
	}
	return nil
}

func (p *trackedProgram) IsAlive(
	ctx context.Context,
) (bool, error) {
	if p.pid <= 0 {
		return false, nil
	}
	members, err := membersOf(ctx, p.pid)
	if err != nil {
		return false, err
	}
	starts, err := startsOf(ctx, members)
	if err != nil {
		return false, err
	}
	if !p.recognisesAny(starts) {
		return false, nil
	}

	p.starts = starts
	return anyRuns(ctx, p.pid, slices.Collect(maps.Keys(starts))), nil
}

func (p *trackedProgram) recognisesAny(
	starts map[int]string,
) bool {
	for pid, start := range starts {
		if isSameStart(p.starts[pid], start) {
			return true
		}
	}
	return false
}
