//go:build !windows

package folderrecord

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func lock(
	path string,
) (func(), error) {
	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	err = holdFile(file)
	if err != nil && !isUnsupported(err) {
		return nil, errors.Join(err, file.Close())
	}
	return func() { _ = file.Close() }, nil
}

func holdFile(
	file *os.File,
) error {
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
