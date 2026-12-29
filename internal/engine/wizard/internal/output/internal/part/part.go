package part

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/redact"
)

const Newest = -1

type Part struct {
	Text string
	Next int64
}

func Read(
	path string,
	freed int64,
	from int64,
	size int64,
	mayGrow bool,
	secrets []string,
) (Part, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return Part{}, fmt.Errorf("read output: %w", err)
	}
	end, err := file.Seek(0, io.SeekEnd)
	end = max(0, end-freed)
	kept := io.NewSectionReader(file, freed, end)
	isNewest := from == Newest
	if isNewest {
		from = max(0, end-size)
	}

	pieces := redact.Pieces(secrets)
	margin := marginOf(pieces)
	start := max(0, from-margin)
	window, readErr := io.ReadAll(io.NewSectionReader(kept, start, from-start+size+margin))
	if err := errors.Join(err, readErr, file.Close()); err != nil {
		return Part{}, fmt.Errorf("read output: %w", err)
	}

	first := min(len(window), int(from-start))
	last := min(len(window), first+int(size))
	if isNewest && from > 0 {
		first += lineStartIn(window[first:last])
	}
	isCut := start+int64(last) < end
	if isCut || mayGrow {
		last = first + wholeIn(window[first:last], size, margin)
	}
	return Part{Text: redact.Between(window, first, last, pieces), Next: start + int64(last)}, nil
}

func marginOf(
	pieces []string,
) int64 {
	if len(pieces) == 0 {
		return 0
	}
	return int64(len(pieces[0]))
}

func lineStartIn(
	text []byte,
) int {
	_, lines, _ := bytes.Cut(text, []byte("\n"))
	if len(lines) == 0 {
		return 0
	}
	return len(text) - len(lines)
}

func wholeIn(
	text []byte,
	size int64,
	margin int64,
) int {
	lines := bytes.LastIndexByte(text, '\n') + 1
	if lines > 0 || int64(len(text)) < size {
		return lines
	}
	cut := len(text) - max(1, int(margin))
	for cut > 1 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return max(1, cut)
}
