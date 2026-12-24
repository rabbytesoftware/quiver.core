//go:build !windows

package folderrecord

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func replaceFile(
	from string,
	to string,
) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	folder, err := os.Open(filepath.Dir(filepath.Clean(to)))
	if err != nil {
		return err
	}
	syncErr := folder.Sync()
	closeErr := folder.Close()
	if isUnsupported(syncErr) {
		return closeErr
	}
	return errors.Join(syncErr, closeErr)
}

func isUnsupported(
	err error,
) bool {
	return errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP)
}

func isInUse(
	_ error,
) bool {
	return false
}
