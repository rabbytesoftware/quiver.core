//go:build darwin || linux

package trim

import (
	"errors"
	"os"
	"path/filepath"
)

func dropBefore(
	file *os.File,
	_ int64,
	lines []byte,
) (freed int64, err error) {
	if err := file.Truncate(0); err != nil {
		return 0, err
	}
	end, err := os.OpenFile(filepath.Clean(file.Name()), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return 0, err
	}
	_, err = end.Write(lines)
	return 0, errors.Join(err, end.Close())
}
