//go:build linux

package process

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	byASignal = 2
	exitField = 49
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
	return err == nil && (told.Code != byASignal || isEndedByAnotherSignal(pid))
}

func isEndedByAnotherSignal(
	pid int,
) bool {
	raw, err := fs.ReadFile(os.DirFS("/proc"), path.Join(strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	fields := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:]))
	if len(fields) <= exitField {
		return false
	}
	code, err := strconv.ParseUint(fields[exitField], 10, 32)
	status := unix.WaitStatus(code)
	return err == nil && status.Signaled() && status.Signal() != unix.SIGKILL
}
