package process

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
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
