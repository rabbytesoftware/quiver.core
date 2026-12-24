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
	if foldersCannotSync(syncErr) {
		return closeErr
	}
	return errors.Join(syncErr, closeErr)
}

func foldersCannotSync(
	err error,
) bool {
	return errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP)
}
