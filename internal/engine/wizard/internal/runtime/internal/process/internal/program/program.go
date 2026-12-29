package program

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/program/internal/start"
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

func systemPID(
	pid int,
) int32 {
	if pid <= 0 || pid > math.MaxInt32 {
		return 0
	}
	return int32(pid)
}
