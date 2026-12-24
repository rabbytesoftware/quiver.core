//go:build darwin || linux

package program

import (
	"errors"
	"fmt"
	"slices"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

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

func (p *program) note() {
	if !p.isGroupOurs() {
		return
	}
	family, err := p.list.Family(p.process)
	if err != nil || !p.isGroupOurs() {
		return
	}
	p.noted = family
}

func (p *program) isGroupOurs() bool {
	return p.process.Group > 0 && slices.ContainsFunc(p.noted, p.isMember)
}

func (p *program) isMember(
	process domainRuntime.ProcessID,
) bool {
	return isIn(process.PID, p.process.Group) && p.list.IsRunning(process)
}

func (p *program) send(
	kind domainstep.SignalKind,
) error {
	sig, err := signalOf(kind)
	if err != nil {
		return err
	}
	if p.isGroupOurs() {
		return deliver(-p.process.Group, sig)
	}

	var failed []error
	for _, process := range slices.DeleteFunc(slices.Clone(p.noted), p.isGone) {
		failed = append(failed, deliver(process.PID, sig))
	}
	return errors.Join(failed...)
}

func (p *program) isGone(
	process domainRuntime.ProcessID,
) bool {
	return !p.list.IsRunning(process)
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
