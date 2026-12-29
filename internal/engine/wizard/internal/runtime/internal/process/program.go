package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type Program interface {
	IsAlive(
		ctx context.Context,
	) (bool, error)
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
	) error
}

func Take(
	ctx context.Context,
	pid int,
	startedAt string,
) (Program, error) {
	if startedAt == "" && isAlive(pid) {
		return nil, fmt.Errorf("take program %d: %w", pid, models.ErrStartUnknown)
	}

	program := &trackedProgram{
		pid:       pid,
		starts:    map[int]string{pid: startedAt},
		stopLimit: defaultStopLimit,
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
