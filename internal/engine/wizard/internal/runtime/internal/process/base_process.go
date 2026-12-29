package process

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/internal/program"
)

// cancelGrace bounds how long Wait waits for a cancelled process to be gone.
const cancelGrace = 5 * time.Second

type baseProcess struct {
	id        string
	cmd       *exec.Cmd
	startedAt string
	config    *models.Config
	status    models.Status
	exitCode  int
	done      chan struct{}
	mu        sync.RWMutex
}

func newBaseProcess(
	ctx context.Context,
	config *models.Config,
) (*baseProcess, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	// #nosec G204 -- command is validated before execution
	cmd := exec.CommandContext(ctx, config.Command[0], config.Command[1:]...)
	cmd.Dir = config.WorkDir

	if len(config.Env) > 0 {
		cmd.Env = append(cmd.Environ(), envMapToSlice(config.Env)...)
	}

	return &baseProcess{
		id:       uuid.New().String(),
		cmd:      cmd,
		config:   config,
		status:   models.StatusPrepared,
		exitCode: -1,
		done:     make(chan struct{}),
	}, nil
}

func (p *baseProcess) ID() string { return p.id }

func (p *baseProcess) PID() int {
	if p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *baseProcess) StartedAt() string { return p.startedAt }

func (p *baseProcess) recordStart(
	ctx context.Context,
) {
	startedAt, err := program.StartedAt(ctx, p.PID())
	if err != nil {
		slog.WarnContext(ctx, "runtime: cannot tell when a program was started", "err", err)
	}
	p.startedAt = startedAt
}

func (p *baseProcess) Status() models.Status {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.status
}

func (p *baseProcess) ExitCode() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.exitCode
}

func (p *baseProcess) Done() <-chan struct{} { return p.done }

// setStatus records a transition, except out of Finished: the exit watcher sets
// it as soon as the process is gone, which can happen between a stop signal being
// sent and the stop marking the process Stopping. Letting that late write win left
// an exited process reported as stopping for good.
func (p *baseProcess) setStatus(
	status models.Status,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.IsFinished() {
		return
	}
	p.status = status
}

func (p *baseProcess) Wait(
	ctx context.Context,
) error {
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		p.awaitKilled()
		return ctx.Err()
	}
}

// awaitKilled gives a process whose context was cancelled the time its kill
// needs. exec.CommandContext starts the kill when the context ends, but only
// in its own goroutine: returning at once lets the caller go on, and a daemon
// shutting down exit, before a tree kill that is still running (taskkill on
// Windows) has reached the arrow's children, which are then left orphaned.
func (p *baseProcess) awaitKilled() {
	timer := time.NewTimer(cancelGrace)
	defer timer.Stop()
	select {
	case <-p.done:
	case <-timer.C:
	}
}

func (p *baseProcess) startCommon() error {
	p.mu.Lock()
	if p.status != models.StatusPrepared {
		p.mu.Unlock()
		return models.ErrInvalidState
	}
	p.mu.Unlock()

	awaitReleased, err := hold.Start(context.Background(), p.cmd, p.config.OutputPath)
	if err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}

	p.recordStart(context.Background())
	p.setStatus(models.StatusRunning)

	go func() {
		awaitReleased()
		_ = p.cmd.Wait() // #nosec G104 -- exit code is read from ProcessState below

		p.mu.Lock()
		if p.cmd.ProcessState != nil {
			p.exitCode = p.cmd.ProcessState.ExitCode()
		}
		p.status = models.StatusFinished
		p.mu.Unlock()

		close(p.done)
	}()

	return nil
}

func (p *baseProcess) stopWithTimeout(
	ctx context.Context,
	timeout time.Duration,
	send func() error,
	transitioning models.Status,
) error {
	if err := send(); err != nil {
		return err
	}

	p.setStatus(transitioning)

	timeoutCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		timeoutCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	select {
	case <-p.done:
		return nil
	case <-timeoutCtx.Done():
		if timeout > 0 && timeoutCtx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("timeout after %v: %w", timeout, models.ErrKillTimeout)
		}
		return timeoutCtx.Err()
	}
}

func envMapToSlice(
	env map[string]string,
) []string {
	if env == nil {
		return nil
	}
	slice := make([]string, 0, len(env))
	for k, v := range env {
		slice = append(slice, fmt.Sprintf("%s=%s", k, v))
	}
	return slice
}
