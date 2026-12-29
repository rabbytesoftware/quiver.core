package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type Program interface {
	Signal(
		ctx context.Context,
		kind domainstep.SignalKind,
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
		pid:    pid,
		starts: map[int]string{pid: startedAt},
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
