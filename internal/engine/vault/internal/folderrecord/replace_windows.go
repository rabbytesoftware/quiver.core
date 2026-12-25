//go:build windows

package folderrecord

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func replaceFile(
	from string,
	to string,
) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := os.Chmod(to, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err = whileInUse(isInUse, pause, func() error {
		return windows.MoveFileEx(source, target, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
	})
	if err != nil {
		return &os.LinkError{Op: "replace", Old: from, New: to, Err: err}
	}
	return nil
}

func isInUse(
	err error,
) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
