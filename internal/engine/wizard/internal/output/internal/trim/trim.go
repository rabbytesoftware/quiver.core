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
	freed int64,
	limit int64,
	tail int64,
) (removed, nowFreed int64, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, freed, fmt.Errorf("trim: %w", err)
	}
	if info.Size()-freed <= limit {
		return 0, freed, nil
	}

	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return 0, freed, fmt.Errorf("trim: %w", err)
	}
	last, err := io.ReadAll(io.NewSectionReader(file, info.Size()-tail, tail))
	if err != nil {
		return 0, freed, fmt.Errorf("trim: %w", errors.Join(err, file.Close()))
	}
	lines := fromLineStart(last)
	from := info.Size() - int64(len(lines))
	nowFreed, err = dropBefore(file, from, lines)
	if err := errors.Join(err, file.Close()); err != nil {
		return from - freed, nowFreed, fmt.Errorf("trim: %w", err)
	}
	return from - freed, nowFreed, nil
}

func fromLineStart(
	last []byte,
) []byte {
	_, lines, found := bytes.Cut(last, []byte("\n"))
	if !found {
		return last
	}
	return lines
}
