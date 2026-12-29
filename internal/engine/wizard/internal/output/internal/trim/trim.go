package trim

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func ToTail(
	path string,
	limit int64,
	tail int64,
) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("trim: %w", err)
	}
	if info.Size() <= limit {
		return nil
	}

	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("trim: %w", err)
	}
	kept, err := io.ReadAll(io.NewSectionReader(file, info.Size()-tail, tail))
	if err == nil {
		err = file.Truncate(0)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("trim: %w", err)
	}
	return putBack(path, fromLineStart(kept))
}

func fromLineStart(
	kept []byte,
) []byte {
	_, lines, found := bytes.Cut(kept, []byte("\n"))
	if !found {
		return kept
	}
	return lines
}

func putBack(
	path string,
	kept []byte,
) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return fmt.Errorf("trim: put back: %w", err)
	}
	_, err = file.Write(kept)
	if err := errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("trim: put back: %w", err)
	}
	return nil
}
