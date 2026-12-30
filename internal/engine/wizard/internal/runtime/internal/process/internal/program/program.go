package program

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/program/internal/group"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/program/internal/opened"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/program/internal/start"
)

const (
	defaultStopLimit   = 30 * time.Second
	stopLookInterval   = 100 * time.Millisecond
	followLookInterval = time.Second
)

type Program interface {
	HasEnded(
		ctx context.Context,
	) bool
	Signal(
		ctx context.Context,
		kind domainstep.SignalKind,
	) error
	StopWithin(
		limit time.Duration,
	)
	AwaitStop(
		ctx context.Context,
	) error
	AwaitEnd(
		ctx context.Context,
	) domainRuntime.ExecutionOutcome
}

type Identity struct {
	PID       int
	StartedAt string
}

type trackedProgram struct {
	leader    int32
	starts    map[int32]string
	stopLimit time.Duration
	signal    func(ctx context.Context, pid int, kind domainstep.SignalKind) error
}

func Take(
	ctx context.Context,
	pid int,
	startedAt string,
	signal func(ctx context.Context, pid int, kind domainstep.SignalKind) error,
) (Program, error) {
	leader := systemPID(pid)
	program := &trackedProgram{
		leader:    leader,
		starts:    map[int32]string{leader: startedAt},
		stopLimit: defaultStopLimit,
		signal:    signal,
	}
	err := program.requireAlive(ctx)
	if errors.Is(err, models.ErrProgramGone) {
		return nil, fmt.Errorf("take program: %w", err)
	}
	if err != nil {
		slog.WarnContext(ctx, "runtime: a program can't be looked at for now", "pid", pid, "err", err)
	}
	return program, nil
}

func StartedAt(
	ctx context.Context,
	pid int,
) (string, error) {
	leader := systemPID(pid)
	starts, err := start.Of(ctx, []int32{leader})
	if err != nil {
		return "", fmt.Errorf("start time of pid %d: %w", pid, err)
	}
	return starts[leader], nil
}

func OpenedFrom(
	ctx context.Context,
	executables []string,
) (map[string]Identity, error) {
	pids, err := opened.OldestOf(ctx, executables)
	if err != nil {
		return nil, err
	}
	starts, err := start.Of(ctx, slices.Collect(maps.Values(pids)))
	if err != nil {
		return nil, fmt.Errorf("start times: %w", err)
	}

	programs := make(map[string]Identity, len(pids))
	for executable, pid := range pids {
		if starts[pid] == "" {
			continue
		}
		programs[executable] = Identity{PID: int(pid), StartedAt: starts[pid]}
	}
	return programs, nil
}

func AddressOf(
	pid int,
) int {
	return group.AddressOf(pid)
}

func systemPID(
	pid int,
) int32 {
	if pid <= 0 || pid > math.MaxInt32 {
		return 0
	}
	return int32(pid)
}

func (p *trackedProgram) Signal(
	ctx context.Context,
	kind domainstep.SignalKind,
) error {
	if err := p.requireAlive(ctx); err != nil {
		return fmt.Errorf("signal program: %w", err)
	}
	return p.signal(ctx, int(p.leader), kind)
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
			return fmt.Errorf("pid %d: %w", p.leader, errors.Join(models.ErrStillRunning, err))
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
		return fmt.Errorf("pid %d: %w", p.leader, models.ErrProgramGone)
	}
	return nil
}

func (p *trackedProgram) isAlive(
	ctx context.Context,
) (bool, error) {
	if p.leader <= 0 {
		return false, nil
	}
	members, err := group.MembersOf(ctx, p.leader)
	if err != nil {
		return false, err
	}
	starts, err := start.Of(ctx, members)
	if err != nil {
		return false, err
	}
	if !p.recognisesAny(starts) {
		return false, nil
	}

	p.starts = starts
	return group.AnyRuns(ctx, p.leader, slices.Collect(maps.Keys(starts))), nil
}

func (p *trackedProgram) recognisesAny(
	starts map[int32]string,
) bool {
	for pid, seen := range starts {
		if start.IsSame(p.starts[pid], seen) {
			return true
		}
	}
	return false
}
