package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const (
	defaultStopLimit   = 30 * time.Second
	stopLookInterval   = 100 * time.Millisecond
	followLookInterval = time.Second
)

type trackedProgram struct {
	pid       int
	starts    map[int]string
	stopLimit time.Duration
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

func (p *trackedProgram) StopWithin(
	limit time.Duration,
) {
	p.stopLimit = limit
}

func (p *trackedProgram) AwaitStop(
	ctx context.Context,
) error {
	limited, cancel := context.WithTimeout(ctx, p.stopLimit)
	defer cancel()
	return p.lookUntilGone(limited, stopLookInterval)
}

func (p *trackedProgram) HasEnded(
	ctx context.Context,
) bool {
	alive, err := p.isAlive(ctx)
	return err == nil && !alive
}

func (p *trackedProgram) AwaitEnd(
	ctx context.Context,
) domainRuntime.ExecutionOutcome {
	if err := p.lookUntilGone(ctx, followLookInterval); err != nil {
		slog.InfoContext(ctx, "runtime: program no longer followed", "err", err)
		return domainRuntime.ExecutionOutcomeCancelled
	}
	return domainRuntime.ExecutionOutcomeUnknown
}

func (p *trackedProgram) lookUntilGone(
	ctx context.Context,
	lookEvery time.Duration,
) error {
	looks := time.NewTicker(lookEvery)
	defer looks.Stop()

	for {
		alive, err := p.isAlive(ctx)
		if err == nil && !alive {
			return nil
		}
		if !isTimeToLook(ctx, looks.C) {
			return fmt.Errorf("pid %d: %w", p.pid, errors.Join(models.ErrStillRunning, err))
		}
	}
}

func isTimeToLook(
	ctx context.Context,
	looks <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-looks:
		return true
	}
}

func (p *trackedProgram) requireAlive(
	ctx context.Context,
) error {
	alive, err := p.isAlive(ctx)
	if err != nil {
		return err
	}
	if !alive {
		return fmt.Errorf("pid %d: %w", p.pid, models.ErrProgramGone)
	}
	return nil
}

func (p *trackedProgram) isAlive(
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
