//go:build darwin || linux

package trim

import (
	"errors"
	"os"
	"path/filepath"
)

func dropBefore(
	file *os.File,
	freed int64,
	from int64,
	lines []byte,
) (removed, nowFreed int64, err error) {
	if err := file.Truncate(0); err != nil {
		return 0, freed, err
	}
	end, err := os.OpenFile(filepath.Clean(file.Name()), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return from - freed, 0, err
	}
	_, err = end.Write(lines)
	return from - freed, 0, errors.Join(err, end.Close())
}
