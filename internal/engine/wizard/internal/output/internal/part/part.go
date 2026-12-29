package part

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type Part struct {
	Text  string
	Next  int64
	Reset bool
}

func Read(
	path string,
	since int64,
	size int64,
	mayGrow bool,
) (Part, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return Part{}, fmt.Errorf("read output: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		return Part{}, fmt.Errorf("read output: %w", errors.Join(err, file.Close()))
	}

	isReset := since > info.Size()
	isNewest := isReset || since == 0
	from := since
	if isNewest {
		from = max(0, info.Size()-size)
	}
	text, err := io.ReadAll(io.NewSectionReader(file, from, size))
	if err := errors.Join(err, file.Close()); err != nil {
		return Part{}, fmt.Errorf("read output: %w", err)
	}

	if isNewest && from > 0 {
		whole := fromLineStart(text)
		from += int64(len(text) - len(whole))
		text = whole
	}
	if mayGrow {
		text = wholeLines(text, size)
	}
	return Part{Text: string(text), Next: from + int64(len(text)), Reset: isReset}, nil
}

func fromLineStart(
	text []byte,
) []byte {
	_, lines, found := bytes.Cut(text, []byte("\n"))
	if !found {
		return text
	}
	return lines
}

func wholeLines(
	text []byte,
	size int64,
) []byte {
	end := bytes.LastIndexByte(text, '\n') + 1
	if end == 0 && int64(len(text)) == size {
		return text
	}
	return text[:end]
}
