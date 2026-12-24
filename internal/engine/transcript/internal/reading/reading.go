package reading

import (
	"context"
	"slices"
	"unicode/utf8"
)

const partBytes = 64 << 10

type follower struct {
	source   Source
	position int64
	rest     []byte
	parts    chan<- string
}

func Follow(
	ctx context.Context,
	source Source,
	kept []byte,
	next int64,
	parts chan<- string,
) error {
	whole := wholeRunes(kept)
	f := &follower{source: source, position: next, rest: kept[whole:], parts: parts}

	if err := f.send(ctx, kept[:whole]); err != nil {
		return err
	}
	for {
		ended, err := f.step(ctx)
		if ended || err != nil {
			return err
		}
	}
}

func (f *follower) step(
	ctx context.Context,
) (bool, error) {
	changed := f.source.Changed()
	end, finished := f.source.End()

	text, err := f.next(end, finished)
	if err != nil {
		return false, err
	}
	if len(text) > 0 {
		return false, f.send(ctx, text)
	}
	if finished {
		return len(f.rest) == 0, nil
	}

	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-changed:
		return false, nil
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
	text, err := f.read(limit)
	if err != nil {
		return nil, err
	}

	isTheLastOfIt := finished && (len(text) == 0 || f.position >= end)
	text = slices.Concat(f.rest, text)
	whole := wholeRunes(text)
	if isTheLastOfIt {
		whole = len(text)
	}
	f.rest = text[whole:]
	return text[:whole], nil
}

func (f *follower) read(
	limit int64,
) ([]byte, error) {
	if limit <= 0 {
		return nil, nil
	}
	text, at, err := f.source.Read(f.position, limit)
	if err != nil {
		return nil, err
	}
	if at > f.position {
		return nil, ErrPassed
	}
	f.position += int64(len(text))
	return text, nil
}

func (f *follower) send(
	ctx context.Context,
	text []byte,
) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case f.parts <- string(text):
		return nil
	}
}

func wholeRunes(
	text []byte,
) int {
	start := lastRuneStart(text)
	if start < 0 || utf8.FullRune(text[start:]) {
		return len(text)
	}
	return start
}

func lastRuneStart(
	text []byte,
) int {
	start := len(text) - 1
	for start > len(text)-utf8.UTFMax && start >= 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	return start
}
