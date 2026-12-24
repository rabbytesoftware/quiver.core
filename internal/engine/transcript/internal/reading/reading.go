package reading

import (
	"context"
	"unicode/utf8"
)

const partBytes = 64 << 10

type Source interface {
	Read(
		from int64,
		limit int64,
	) ([]byte, int64, error)
	Changed() <-chan struct{}
	End() (int64, bool)
}

type follower struct {
	source   Source
	position int64
	parts    chan<- string
}

func Follow(
	ctx context.Context,
	source Source,
	kept []byte,
	next int64,
) <-chan string {
	parts := make(chan string)
	f := &follower{source: source, position: next, parts: parts}
	go f.run(ctx, kept, parts)
	return parts
}

func (f *follower) run(
	ctx context.Context,
	kept []byte,
	parts chan string,
) {
	defer close(parts)
	whole := wholeRunes(kept)
	f.position -= int64(len(kept) - whole)

	more := f.send(ctx, kept[:whole])
	for more {
		more = f.step(ctx)
	}
}

func (f *follower) step(
	ctx context.Context,
) bool {
	changed := f.source.Changed()
	end, finished := f.source.End()

	text, err := f.next(end, finished)
	if err != nil {
		return false
	}
	if len(text) > 0 {
		return f.send(ctx, text)
	}
	if finished {
		return false
	}

	select {
	case <-ctx.Done():
		return false
	case <-changed:
		return true
	}
}

func (f *follower) next(
	end int64,
	finished bool,
) ([]byte, error) {
	limit := int64(partBytes)
	if finished {
		limit = min(limit, end-f.position)
	}
	if limit <= 0 {
		return nil, nil
	}

	text, at, err := f.source.Read(f.position, limit)
	if err != nil {
		return nil, err
	}

	whole := wholeRunes(text)
	if finished && whole == 0 {
		whole = len(text)
	}
	f.position = at + int64(whole)
	return text[:whole], nil
}

func (f *follower) send(
	ctx context.Context,
	text []byte,
) bool {
	select {
	case <-ctx.Done():
		return false
	case f.parts <- string(text):
		return true
	}
}

func wholeRunes(
	text []byte,
) int {
	for back := 1; back <= min(utf8.UTFMax-1, len(text)); back++ {
		start := len(text) - back
		if !utf8.RuneStart(text[start]) {
			continue
		}
		return start + completeLen(text[start:])
	}
	return len(text)
}

func completeLen(
	last []byte,
) int {
	if utf8.FullRune(last) {
		return len(last)
	}
	return 0
}
