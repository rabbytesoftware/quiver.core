//go:build darwin || linux

package hold

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func watch(
	output *os.File,
	path string,
) (awaitReleased func(), forget func(), err error) {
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
