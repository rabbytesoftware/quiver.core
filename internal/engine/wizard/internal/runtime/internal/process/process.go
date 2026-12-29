package process

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/program"
)

type (
	Program  = program.Program
	Identity = program.Identity
)

type Process interface {
	ID() string
	PID() int
	StartedAt() string
	Status() models.Status
	Done() <-chan struct{}

	Stop(ctx context.Context) error
	Kill(ctx context.Context) error
	Interrupt(ctx context.Context) error

	Wait(ctx context.Context) error
	Close() error
	ExitCode() int

	Output() string
	Error() string
	StreamOutput() <-chan string
	StreamError() <-chan string
}

func New(
	ctx context.Context,
	config *models.Config,
) (Process, error) {
	return newProcess(ctx, config)
}

func OpenedFrom(
	ctx context.Context,
	executables []string,
) (map[string]Identity, error) {
	return program.OpenedFrom(ctx, executables)
}

func Take(
	ctx context.Context,
	pid int,
	startedAt string,
) (Program, error) {
	if startedAt == "" && isAlive(pid) {
		return nil, fmt.Errorf("take program %d: %w", pid, models.ErrStartUnknown)
	}
	return program.Take(ctx, pid, startedAt, signalPID)
}
