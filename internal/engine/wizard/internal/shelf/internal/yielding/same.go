package yielding

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func isSame(
	kept string,
	loc string,
) (bool, error) {
	info, err := os.Lstat(loc)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return isSameLink(kept, loc), nil
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	return isSameFile(kept, loc)
}

func isSameLink(
	kept string,
	loc string,
) bool {
	ours, keptErr := os.Readlink(kept)
	theirs, locErr := os.Readlink(loc)
	return keptErr == nil && locErr == nil && ours == theirs
}

func isSameFile(
	kept string,
	loc string,
) (bool, error) {
	info, err := os.Lstat(kept)
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	ours, keptErr := os.ReadFile(filepath.Clean(kept))
	theirs, locErr := os.ReadFile(filepath.Clean(loc))
	return bytes.Equal(ours, theirs), errors.Join(keptErr, locErr)
}
