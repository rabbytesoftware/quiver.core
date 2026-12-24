package reading

import (
	"context"
	"errors"
	"unicode/utf8"
)

const partBytes = 64 << 10

var ErrStopped = errors.New("following was stopped")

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
	stopped  <-chan struct{}
	position int64
	parts    chan<- string
}

func Follow(
	ctx context.Context,
	stopped <-chan struct{},
	source Source,
	kept []byte,
	next int64,
	parts chan<- string,
) error {
	f := &follower{source: source, stopped: stopped, position: next, parts: parts}
	whole := wholeRunes(kept)
	f.position -= int64(len(kept) - whole)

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
		return true, nil
	}

	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-f.stopped:
		return false, ErrStopped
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
) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.stopped:
		return ErrStopped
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
