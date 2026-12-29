//go:build darwin || linux

package hold

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func mark(
	output *os.File,
) error {
	return unix.Flock(int(output.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

func awaitFree(
	path string,
) {
	asking, err := os.Open(filepath.Clean(path))
	if err != nil {
		return
	}
	defer func() { _ = asking.Close() }()

	for errors.Is(unix.Flock(int(asking.Fd()), unix.LOCK_EX), unix.EINTR) {
	}
	_ = unix.Flock(int(asking.Fd()), unix.LOCK_UN)
}
