//go:build darwin

package process

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	zombie     = 5
	oneProcess = 1
	byASignal  = 2
	answerSize = 26
	howField   = 2
)

func awaitFirst(
	pid int,
) error {
	if pid <= 0 {
		return fmt.Errorf("process: wait for %d: %w", pid, unix.ESRCH)
	}
	queue, err := unix.Kqueue()
	if err != nil {
		return fmt.Errorf("process: wait for %d: %w", pid, err)
	}
	defer func() { _ = unix.Close(queue) }()

	end := []unix.Kevent_t{{
		Ident:  uint64(pid),
		Filter: unix.EVFILT_PROC,
		Flags:  unix.EV_ADD | unix.EV_ONESHOT,
		Fflags: unix.NOTE_EXIT,
	}}
	_, err = unix.Kevent(queue, end, nil, nil)
	for err == nil || errors.Is(err, unix.EINTR) {
		var told int
		told, err = unix.Kevent(queue, nil, end, nil)
		if told > 0 {
			return awaitShown(pid)
		}
	}
	if errors.Is(err, unix.ESRCH) {
		return awaitShown(pid)
	}
	return fmt.Errorf("process: wait for %d: %w", pid, err)
}

func awaitShown(
	pid int,
) error {
	_, failed := howItEnds(pid)
	for failed == unix.EINTR {
		_, failed = howItEnds(pid)
	}
	if failed != 0 && failed != unix.ECHILD {
		return fmt.Errorf("process: wait until %d is shown as ended: %w", pid, failed)
	}
	return nil
}

func hasEnded(
	pid int,
) bool {
	found, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return err == nil && found.Proc.P_stat == zombie
}

func awaitEndByItself(
	pid int,
) bool {
	how, failed := howItEnds(pid)
	for failed == unix.EINTR {
		how, failed = howItEnds(pid)
	}
	return failed == 0 && (how != byASignal || isEndedByAnotherSignal(pid))
}

func howItEnds(
	pid int,
) (int32, unix.Errno) {
	var told [answerSize]int32
	_, _, failed := unix.Syscall6(unix.SYS_WAITID, oneProcess, uintptr(pid), uintptr(unsafe.Pointer(&told[0])),
		unix.WEXITED|unix.WNOWAIT, 0, 0)
	return told[howField], failed
}

func isEndedByAnotherSignal(
	pid int,
) bool {
	found, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return false
	}
	status := unix.WaitStatus(found.Proc.P_xstat)
	return status.Signaled() && status.Signal() != unix.SIGKILL
}
