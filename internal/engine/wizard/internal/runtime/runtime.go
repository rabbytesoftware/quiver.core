package runtime

import (
	"context"
	stdruntime "runtime"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type (
	Process = process.Process
	Status  = models.Status
	Config  = models.Config
	Program = proclist.Entry
)

const (
	StatusPrepared = models.StatusPrepared
	StatusRunning  = models.StatusRunning
	StatusStopping = models.StatusStopping
	StatusKilling  = models.StatusKilling
	StatusFinished = models.StatusFinished
)

const endPoll = 50 * time.Millisecond

type Runtime interface {
	Start(
		ctx context.Context,
		config *Config,
	) (Process, error)

	SignalPID(
		ctx context.Context,
		pid int,
		sig domainstep.SignalKind,
	) error

	ProcessAlive(
		pid int,
	) bool

	StartedAt(
		pid int,
	) time.Time

	IsSame(
		pid int,
		startedAt time.Time,
	) bool

	Watch(
		pid int,
		startedAt time.Time,
	) func() bool

	Programs(
		ctx context.Context,
	) ([]Program, error)

	End(
		ctx context.Context,
		pid int,
		patience time.Duration,
	) error
}

func NewConfig(
	command []string,
) *Config {
	return models.NewConfig(command)
}

type runtime struct {
	os     string
	list   proclist.Proclist
	ticker Ticker
}

func New(
	ticker Ticker,
) (Runtime, error) {
	return newForOS(stdruntime.GOOS, ticker)
}

func newForOS(
	os string,
	ticker Ticker,
) (Runtime, error) {
	if !isSupportedOS(os) {
		return nil, ErrUnsupportedOS
	}
	return &runtime{os: os, list: proclist.New(), ticker: ticker}, nil
}

func (r *runtime) Start(
	ctx context.Context,
	config *Config,
) (Process, error) {
	return process.New(ctx, config)
}

// signal dispatches a SignalKind to a live Process handle.
// Used internally by tests; production code uses SignalPID with a known PID.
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

func (r *runtime) SignalPID(
	ctx context.Context,
	pid int,
	sig domainstep.SignalKind,
) error {
	return process.SignalPID(ctx, pid, sig)
}

func (r *runtime) ProcessAlive(pid int) bool {
	return process.IsAlive(pid)
}

func (r *runtime) StartedAt(
	pid int,
) time.Time {
	started, err := r.list.StartedAt(pid)
	if err != nil {
		return time.Time{}
	}
	return started
}

func (r *runtime) IsSame(
	pid int,
	startedAt time.Time,
) bool {
	if pid <= 0 || startedAt.IsZero() {
		return false
	}
	started, err := r.list.StartedAt(pid)
	return err == nil && r.list.SameStart(started, startedAt)
}

func (r *runtime) Watch(
	pid int,
	startedAt time.Time,
) func() bool {
	mark, err := r.list.Mark(pid)
	if err != nil || !r.IsSame(pid, startedAt) {
		return alreadyGone
	}
	return func() bool { return r.hasMark(pid, mark) }
}

func alreadyGone() bool {
	return false
}

func (r *runtime) hasMark(
	pid int,
	mark int64,
) bool {
	now, err := r.list.Mark(pid)
	return err == nil && now == mark
}

func (r *runtime) Programs(
	ctx context.Context,
) ([]Program, error) {
	return r.list.List(ctx)
}

func (r *runtime) End(
	ctx context.Context,
	pid int,
	patience time.Duration,
) error {
	ticks, stop := r.ticker(endPoll)
	defer stop()
	return process.End(ctx, pid, patience, ticks)
}

func isSupportedOS(os string) bool {
	switch os {
	case "darwin", "linux", "windows":
		return true
	default:
		return false
	}
}
