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
) (removed int64, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("trim: %w", err)
	}
	if info.Size() <= limit {
		return 0, nil
	}

	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return 0, fmt.Errorf("trim: %w", err)
	}
	kept, err := io.ReadAll(io.NewSectionReader(file, info.Size()-tail, tail))
	if err == nil {
		err = file.Truncate(0)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return 0, fmt.Errorf("trim: %w", err)
	}
	lines := fromLineStart(kept)
	return info.Size() - int64(len(lines)), putBack(path, lines)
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
