//go:build darwin

package process

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

const zombie = 5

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
			return nil
		}
	}
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	return fmt.Errorf("process: wait for %d: %w", pid, err)
}

func hasEnded(
	pid int,
) bool {
	found, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return err == nil && found.Proc.P_stat == zombie
}
