//go:build !windows

package flock

import (
	"errors"
	"log/slog"
	"os"
	"syscall"
)

func try(
	file *os.File,
) (bool, error) {
	return judge(file.Name(), syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
}

func judge(
	path string,
	err error,
) (bool, error) {
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EINVAL) {
		slog.Warn("filelock: this file system has no locks, a second Core here stays unnoticed", "path", path, "err", err)
		return true, nil
	}
	return err == nil, err
}
