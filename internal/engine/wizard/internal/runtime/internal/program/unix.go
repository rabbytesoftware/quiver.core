//go:build darwin || linux

package program

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const settledAfter = 60

func groupOf(
	process domainRuntime.Process,
) int {
	if process.Group == 0 && isIn(process.PID, process.PID) {
		return process.PID
	}
	return process.Group
}

func isIn(
	pid int,
	group int,
) bool {
	found, err := syscall.Getpgid(pid)
	return err == nil && pid > 0 && found == group
}

func (p *program) isMember(
	process domainRuntime.ProcessID,
) bool {
	return p.process.Group > 0 && isIn(process.PID, p.process.Group) && p.list.IsRunning(process)
}

func (p *program) send(
	ctx context.Context,
	kind domainstep.SignalKind,
) error {
	sig, err := signalOf(kind)
	if err != nil {
		return err
	}
	if len(p.process.Spared) == 0 && slices.ContainsFunc(p.noted, p.isMember) {
		return deliver(-p.process.Group, sig)
	}
	return p.sendEach(ctx, sig)
}

func (p *program) sendEach(
	ctx context.Context,
	sig syscall.Signal,
) error {
	var failed []error
	var told []domainRuntime.ProcessID
	for next := p.noted; len(next) > 0; next = p.startedMeanwhile(told) {
		if len(told) > 0 && ctx.Err() != nil {
			return errors.Join(append(failed, errOutOfTime(ctx))...)
		}
		told = append(told, next...)
		failed = append(failed, p.sendAll(next, sig))
	}
	return errors.Join(failed...)
}

func (p *program) sendAll(
	processes []domainRuntime.ProcessID,
	sig syscall.Signal,
) error {
	failed := make([]error, 0, len(processes))
	for _, process := range processes {
		failed = append(failed, p.sendOne(process, sig))
	}
	return errors.Join(failed...)
}

func (p *program) sendOne(
	process domainRuntime.ProcessID,
	sig syscall.Signal,
) error {
	if p.isGone(process) {
		return nil
	}
	return deliver(process.PID, sig)
}

func (p *program) startedMeanwhile(
	told []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	p.Look()
	return slices.DeleteFunc(slices.Clone(p.noted), func(
		process domainRuntime.ProcessID,
	) bool {
		return slices.Contains(told, process)
	})
}

func signalOf(
	kind domainstep.SignalKind,
) (syscall.Signal, error) {
	switch kind {
	case domainstep.SignalKindGraceful:
		return syscall.SIGTERM, nil
	case domainstep.SignalKindKill:
		return syscall.SIGKILL, nil
	case domainstep.SignalKindInterrupt:
		return syscall.SIGINT, nil
	default:
		return 0, fmt.Errorf("%w: %s", ErrInvalidSignal, kind)
	}
}

func deliver(
	target int,
	sig syscall.Signal,
) error {
	if err := syscall.Kill(target, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("program: signal %d: %w", target, err)
	}
	return nil
}
