package runtime

import (
	"context"
	stdruntime "runtime"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process"
)

type (
	Process  = process.Process
	Program  = process.Program
	Identity = process.Identity
	Status   = models.Status
	Config   = models.Config
)

const (
	StatusPrepared = models.StatusPrepared
	StatusRunning  = models.StatusRunning
	StatusStopping = models.StatusStopping
	StatusKilling  = models.StatusKilling
	StatusFinished = models.StatusFinished
)

type Runtime interface {
	Start(
		ctx context.Context,
		config *Config,
	) (Process, error)

	Take(
		ctx context.Context,
		pid int,
		startedAt string,
	) (Program, error)

	OpenedFrom(
		ctx context.Context,
		executables []string,
	) (map[string]Identity, error)
}

func NewConfig(
	command []string,
) *Config {
	return models.NewConfig(command)
}

type runtime struct {
	os string
}

func New() (Runtime, error) {
	return newForOS(stdruntime.GOOS)
}

func newForOS(
	os string,
) (Runtime, error) {
	if !isSupportedOS(os) {
		return nil, ErrUnsupportedOS
	}
	return &runtime{os: os}, nil
}

func (r *runtime) Start(
	ctx context.Context,
	config *Config,
) (Process, error) {
	return process.New(ctx, config)
}

func (r *runtime) signal(
	ctx context.Context,
	proc Process,
	sig domainstep.SignalKind,
) error {
	switch sig {
	case domainstep.SignalKindGraceful:
		return proc.Stop(ctx)
	case domainstep.SignalKindKill:
		return proc.Kill(ctx)
	case domainstep.SignalKindInterrupt:
		return proc.Interrupt(ctx)
	default:
		return ErrInvalidSignal
	}
}

func (r *runtime) Take(
	ctx context.Context,
	pid int,
	startedAt string,
) (Program, error) {
	return process.Take(ctx, pid, startedAt)
}

func (r *runtime) OpenedFrom(
	ctx context.Context,
	executables []string,
) (map[string]Identity, error) {
	return process.OpenedFrom(ctx, executables)
}

func isSupportedOS(os string) bool {
	switch os {
	case "darwin", "linux", "windows":
		return true
	default:
		return false
	}
}
