//go:build windows

package flock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

const (
	flags           = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	farBehindTheEnd = 1
)

func try(
	file *os.File,
) (bool, error) {
	err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &windows.Overlapped{OffsetHigh: farBehindTheEnd})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
