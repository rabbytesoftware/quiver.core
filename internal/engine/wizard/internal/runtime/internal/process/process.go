package process

import (
	"context"
	"fmt"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type Process interface {
	ID() string
	PID() int
	Status() models.Status
	Done() <-chan struct{}

	Stop(ctx context.Context) error
	Kill(ctx context.Context) error
	Interrupt(ctx context.Context) error

	Wait(ctx context.Context) error
	ExitCode() int
}

func New(
	ctx context.Context,
	config *models.Config,
) (Process, error) {
	return newProcess(ctx, config)
}

func SignalPID(
	ctx context.Context,
	pid int,
	sig domainstep.SignalKind,
) error {
	return signalPID(ctx, pid, sig)
}

func IsAlive(
	pid int,
) bool {
	return isAlive(pid)
}

func End(
	ctx context.Context,
	pid int,
	patience time.Duration,
	ticks <-chan time.Time,
) error {
	if pid <= 0 {
		return fmt.Errorf("invalid PID: %d", pid)
	}
	return end(ctx, pid, patience, ticks)
}

func awaitGone(
	ctx context.Context,
	gone func() bool,
	patience time.Duration,
	ticks <-chan time.Time,
) bool {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	for !gone() && ctx.Err() == nil {
		awaitTick(ctx, ticks)
	}
	return gone()
}

func awaitTick(
	ctx context.Context,
	ticks <-chan time.Time,
) {
	select {
	case <-ctx.Done():
	case <-ticks:
	}
}
