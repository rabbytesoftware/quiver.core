//go:build darwin || linux

package hold

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func openToPrint(
	path string,
) (*os.File, error) {
	return os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_APPEND, 0)
}

func watch(
	output *os.File,
	path string,
) (awaitReleased, forget func(), err error) {
	asking, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, nil, err
	}
	forget = func() { _ = asking.Close() }
	if err := unix.Flock(int(output.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		forget()
		return nil, nil, err
	}
	return func() {
		defer forget()
		for errors.Is(unix.Flock(int(asking.Fd()), unix.LOCK_EX), unix.EINTR) {
		}
		_ = unix.Flock(int(asking.Fd()), unix.LOCK_UN)
	}, forget, nil
}
