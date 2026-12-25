package recording

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording/internal/cut"
)

const (
	block    = 64 << 10
	lookback = 64
)

type view struct {
	folder   string
	name     string
	older    string
	oldest   int64
	olderEnd int64
	base     int64
	end      int64
}

func (v view) split() int64 {
	return v.olderEnd - v.oldest
}

func (v view) size() int64 {
	return v.end - v.split()
}

func (v view) hasGap() bool {
	return v.olderEnd < v.base
}

func (v view) placeAt(
	position int64,
) int64 {
	if position >= v.base {
		return v.split() + position - v.base
	}
	return max(min(position, v.olderEnd)-v.oldest, 0)
}

func (v view) positionOf(
	place int64,
) int64 {
	if place < v.split() {
		return v.oldest + place
	}
	return v.base + place - v.split()
}

func (v view) startOf(
	part Part,
	end int64,
) (int64, error) {
	start, err := v.readable(end-part.Bytes, end)
	if err != nil {
		return 0, err
	}
	return v.lastLines(min(max(start, v.placeAt(part.From)), end), end, part.Lines)
}

func (v view) readable(
	at int64,
	end int64,
) (int64, error) {
	if at <= 0 {
		return 0, nil
	}
	from := max(at-lookback, 0)
	window, err := v.read(from, min(at+block, end)-from)
	if err != nil {
		return 0, err
	}
	return from + int64(cut.Cut(window, int(at-from))), nil
}

func (v view) lastLines(
	start int64,
	end int64,
	lines int,
) (int64, error) {
	if lines <= 0 {
		return end, nil
	}
	at := end
	for at > start {
		from := max(start, at-block)
		text, err := v.linesIn(from, at, end)
		if err != nil {
			return 0, err
		}
		line, missing := lineFromEnd(text, lines)
		if missing == 0 {
			return from + int64(line), nil
		}
		at, lines = from, missing
	}
	return start, nil
}

func (v view) linesIn(
	from int64,
	to int64,
	end int64,
) ([]byte, error) {
	text, err := v.read(from, to-from)
	if err != nil || to < end {
		return text, err
	}
	return bytes.TrimSuffix(text, []byte("\n")), nil
}

func lineFromEnd(
	text []byte,
	lines int,
) (start, missing int) {
	end := len(text)
	for lines > 0 {
		end = bytes.LastIndexByte(text[:end], '\n')
		if end < 0 {
			return 0, lines
		}
		lines--
	}
	return end + 1, 0
}

func (v view) read(
	from int64,
	limit int64,
) ([]byte, error) {
	older, err := v.readHalf(v.older, from, min(limit, v.split()-from))
	if err != nil {
		return nil, err
	}
	current, err := v.readHalf(currentSuffix, max(from-v.split(), 0), limit-int64(len(older)))
	if err != nil {
		return nil, err
	}
	return append(older, current...), nil
}

func (v view) readHalf(
	suffix string,
	offset int64,
	length int64,
) ([]byte, error) {
	if length <= 0 {
		return nil, nil
	}
	file, err := os.OpenInRoot(v.folder, v.name+suffix)
	if err != nil {
		return nil, noFile(err)
	}
	defer func() { _ = file.Close() }()

	text, err := io.ReadAll(io.NewSectionReader(file, offset, length))
	if err != nil {
		return nil, fmt.Errorf("recording: read: %w", err)
	}
	return text, nil
}
