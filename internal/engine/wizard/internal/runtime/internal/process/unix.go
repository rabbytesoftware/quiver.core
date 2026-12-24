//go:build darwin || linux

package process

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type unixProcess struct {
	*baseProcess
}

func newProcess(
	ctx context.Context,
	config *models.Config,
) (Process, error) {
	if config.ShellWrap {
		joined := strings.Join(config.Command, " ")
		config = config.WithCommand([]string{"sh", "-c", joined})
	}

	base, err := newBaseProcess(ctx, config)
	if err != nil {
		return nil, err
	}

	base.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	base.cmd.Cancel = base.killGroup

	p := &unixProcess{baseProcess: base}

	if err := p.startCommon(); err != nil {
		return nil, err
	}

	return p, nil
}

func (p *baseProcess) killGroup() error {
	if err := signalGroup(p.PID(), syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func (p *unixProcess) Stop(
	ctx context.Context,
) error {
	p.mu.RLock()
	currentStatus := p.status
	timeout := p.config.StopTimeout
	p.mu.RUnlock()

	if currentStatus != models.StatusRunning {
		return models.ErrInvalidState
	}

	return p.stopWithTimeout(
		ctx,
		timeout,
		func() error {
			if err := signalGroup(p.PID(), syscall.SIGTERM); err != nil {
				return fmt.Errorf("failed to stop: %w", err)
			}
			return nil
		},
		models.StatusStopping,
	)
}

func (p *unixProcess) Kill(
	ctx context.Context,
) error {
	p.mu.RLock()
	timeout := p.config.KillTimeout
	p.mu.RUnlock()

	return p.stopWithTimeout(
		ctx,
		timeout,
		func() error {
			if err := signalGroup(p.PID(), syscall.SIGKILL); err != nil {
				// ESRCH is this path's os.ErrProcessDone: signalling the group
				// directly bypasses os.Process's own "already waited for"
				// bookkeeping, so a process that already exited and was reaped
				// surfaces as a missing group rather than os.ErrProcessDone.
				// Either way the caller asked for a dead process and gets one.
				if errors.Is(err, syscall.ESRCH) {
					select {
					case <-p.done:
						return nil
					case <-time.After(timeout):
						return nil
					}
				}
				return fmt.Errorf("failed to kill: %w", err)
			}
			return nil
		},
		models.StatusKilling,
	)
}

func (p *unixProcess) Interrupt(
	ctx context.Context,
) error {
	p.mu.RLock()
	timeout := p.config.StopTimeout
	p.mu.RUnlock()

	return p.stopWithTimeout(
		ctx,
		timeout,
		func() error {
			if err := signalGroup(p.PID(), syscall.SIGINT); err != nil {
				return fmt.Errorf("failed to interrupt: %w", err)
			}
			return nil
		},
		models.StatusStopping,
	)
}

// signalGroup delivers sig to the whole process group led by pid.
//
// newProcess puts every process it spawns into a group of its own (Setpgid
// with Pgid left at zero), so the spawned PID is always that group's leader
// and the negative-PID form reaches it together with everything it forked.
// Signalling the bare PID is not enough once a step is shell-wrapped: /bin/sh
// only exec-optimizes itself into a single simple command, and for anything
// else (`a & wait`, `a; b`, `a && b`) it forks a child and stays on as its
// supervisor. Killing just the shell then orphans that child, which keeps the
// stdout/stderr pipe write-ends it inherited open — so startCommon's scanners
// never reach EOF, cmd.Wait is never called, the shell is never reaped, and
// isAlive keeps reporting its zombie as running for as long as the orphan
// lives. Group-signalling a group of one behaves identically to signalling
// that one PID, so this is the correct call for every spawned process.
func signalGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return fmt.Errorf("invalid PID: %d", pid)
	}
	return syscall.Kill(-pid, sig)
}

// isAlive reports whether pid is still in the process table. A zombie counts
// as alive: signal 0 succeeds against one until its parent reaps it, which is
// exactly why nothing here may leave a spawned process unreaped — see
// signalGroup.
func isAlive(pid int) bool {
	return pid > 0 && syscall.Kill(pid, 0) == nil
}

func signalPID(
	_ context.Context,
	pid int,
	sig domainstep.SignalKind,
) error {
	if pid <= 0 {
		return fmt.Errorf("invalid PID: %d", pid)
	}

	var osSig syscall.Signal
	switch sig {
	case domainstep.SignalKindGraceful:
		osSig = syscall.SIGTERM
	case domainstep.SignalKindKill:
		osSig = syscall.SIGKILL
	case domainstep.SignalKindInterrupt:
		osSig = syscall.SIGINT
	default:
		return fmt.Errorf("unsupported signal: %s: %w", sig, models.ErrInvalidSignal)
	}

	if err := syscall.Kill(signalTarget(pid), osSig); err != nil {
		return fmt.Errorf("signalPID %d: %w", pid, err)
	}
	return nil
}

func signalTarget(
	pid int,
) int {
	if group, err := syscall.Getpgid(pid); err == nil && group != pid {
		return pid
	}
	return -pid
}

func end(
	ctx context.Context,
	pid int,
	patience time.Duration,
	ticks <-chan time.Time,
) error {
	target := signalTarget(pid)
	gone := func() bool { return syscall.Kill(target, 0) != nil }

	if err := askToEnd(target, syscall.SIGTERM); err != nil {
		return err
	}
	if awaitGone(ctx, gone, patience, ticks) {
		return nil
	}

	if err := askToEnd(target, syscall.SIGKILL); err != nil {
		return err
	}
	if !awaitGone(ctx, gone, cancelGrace, ticks) {
		return fmt.Errorf("end %d: %w", pid, models.ErrKillTimeout)
	}
	return nil
}

func askToEnd(
	target int,
	sig syscall.Signal,
) error {
	if err := syscall.Kill(target, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("signal %d: %w", target, err)
	}
	return nil
}
