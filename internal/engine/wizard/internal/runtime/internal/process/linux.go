//go:build linux

package process

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	byASignal   = 2
	fieldsTold  = 32
	statusField = 6
)

func awaitFirst(
	pid int,
) error {
	err := unix.Waitid(unix.P_PID, pid, nil, unix.WEXITED|unix.WNOWAIT, nil)
	for errors.Is(err, unix.EINTR) {
		err = unix.Waitid(unix.P_PID, pid, nil, unix.WEXITED|unix.WNOWAIT, nil)
	}
	if err != nil {
		return fmt.Errorf("process: wait for %d: %w", pid, err)
	}
	return nil
}

func hasEnded(
	pid int,
) bool {
	var told unix.Siginfo
	err := unix.Waitid(unix.P_PID, pid, &told, unix.WEXITED|unix.WNOWAIT|unix.WNOHANG, nil)
	return err == nil && told.Signo == int32(unix.SIGCHLD)
}

func awaitEndByItself(
	pid int,
) bool {
	var told unix.Siginfo
	err := unix.Waitid(unix.P_PID, pid, &told, unix.WEXITED|unix.WNOWAIT, nil)
	for errors.Is(err, unix.EINTR) {
		err = unix.Waitid(unix.P_PID, pid, &told, unix.WEXITED|unix.WNOWAIT, nil)
	}
	status := (*[fieldsTold]int32)(unsafe.Pointer(&told))[statusField]
	isOurs := told.Code == byASignal && status == int32(unix.SIGKILL)
	return err == nil && !isOurs
}
