//go:build darwin || linux

package trim

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func FreedBy(
	_ int64,
) int64 {
	return 0
}

func dropBefore(
	file *os.File,
	from int64,
) error {
	_, err := file.Seek(from, io.SeekStart)
	if err != nil {
		return err
	}
	kept, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	end, err := os.OpenFile(filepath.Clean(file.Name()), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return errors.Join(err, end.Close())
	}
	_, err = end.Write(kept)
	return errors.Join(err, end.Close())
}
