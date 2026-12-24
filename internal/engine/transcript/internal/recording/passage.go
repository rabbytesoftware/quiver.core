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

func (r *recording) Last(
	part Part,
) (Kept, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	size, err := r.currentSize()
	if err != nil {
		return Kept{}, err
	}
	end := max(min(r.base+size, part.To), r.oldest)
	start, err := r.startOf(part, end)
	if err != nil {
		return Kept{}, err
	}
	text, err := r.read(start, end-start)
	if err != nil {
		return Kept{}, err
	}
	return Kept{Text: text, Next: start + int64(len(text)), Truncated: r.hasDropped() || start > r.oldest}, nil
}

func (r *recording) startOf(
	part Part,
	end int64,
) (int64, error) {
	start, err := r.readable(end-part.Bytes, end)
	if err != nil {
		return 0, err
	}
	return r.lastLines(min(max(start, part.From), end), end, part.Lines)
}

func (r *recording) readable(
	at int64,
	end int64,
) (int64, error) {
	if at <= r.oldest {
		return r.oldest, nil
	}
	from := max(at-lookback, r.oldest)
	window, err := r.read(from, min(at+block, end)-from)
	if err != nil {
		return 0, err
	}
	return from + int64(cut.Cut(window, int(at-from))), nil
}

func (r *recording) lastLines(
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
		text, err := r.linesIn(from, at, end)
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

func (r *recording) linesIn(
	from int64,
	to int64,
	end int64,
) ([]byte, error) {
	text, err := r.read(from, to-from)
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

func (r *recording) Read(
	from int64,
	limit int64,
) ([]byte, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	from = max(from, r.oldest)
	text, err := r.read(from, limit)
	return text, from, err
}

func (r *recording) read(
	from int64,
	limit int64,
) ([]byte, error) {
	older, err := r.readHalf(olderSuffix, from-r.oldest, min(limit, r.olderEnd-from))
	if err != nil {
		return nil, err
	}
	current, err := r.readHalf(currentSuffix, max(from, r.olderEnd)-r.base, limit-int64(len(older)))
	if err != nil {
		return nil, err
	}
	return append(older, current...), nil
}

func (r *recording) readHalf(
	suffix string,
	offset int64,
	length int64,
) ([]byte, error) {
	if length <= 0 {
		return nil, nil
	}
	file, err := os.OpenInRoot(r.folder, r.name+suffix)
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
