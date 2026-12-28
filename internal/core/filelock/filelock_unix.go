//go:build !windows

package filelock

import (
	"errors"
	"log/slog"
	"os"
	"syscall"
)

func try(
	file *os.File,
) error {
	return judge(file.Name(), syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
}

func judge(
	path string,
	err error,
) error {
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return ErrHeld
	}
	if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EINVAL) {
		slog.Warn("filelock: this file system has no locks, a second Core here stays unnoticed", "path", path, "err", err)
		return nil
	}
	return err
}
