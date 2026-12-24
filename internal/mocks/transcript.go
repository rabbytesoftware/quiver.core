package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

type Transcript struct {
	OpenFn func(
		ctx context.Context,
		key transcript.Key,
	) (transcript.Sheet, error)
	TailFn func(
		ctx context.Context,
		key transcript.Key,
		lines int,
	) (transcript.Excerpt, error)
	ExcerptFn func(
		ctx context.Context,
		key transcript.Key,
		part transcript.Part,
	) (transcript.Excerpt, error)
	FollowFn func(
		ctx context.Context,
		key transcript.Key,
		lines int,
	) (transcript.Feed, error)
	ResumeFn func(
		ctx context.Context,
		key transcript.Key,
	) error
	CloseFn func(
		ctx context.Context,
		key transcript.Key,
	)
	NoteWritersFn func(
		ctx context.Context,
		key transcript.Key,
		writers []domainRuntime.ProcessID,
	) error
	RenameFn func(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	RemoveFn func(
		ctx context.Context,
		owner domain.Namespace,
	) error
}

func (m *Transcript) Open(
	ctx context.Context,
	key transcript.Key,
) (transcript.Sheet, error) {
	if m.OpenFn != nil {
		return m.OpenFn(ctx, key)
	}
	return transcript.Sheet{}, nil
}

func (m *Transcript) Tail(
	ctx context.Context,
	key transcript.Key,
	lines int,
) (transcript.Excerpt, error) {
	if m.TailFn != nil {
		return m.TailFn(ctx, key, lines)
	}
	return transcript.Excerpt{}, transcript.ErrNotRecorded
}

func (m *Transcript) Excerpt(
	ctx context.Context,
	key transcript.Key,
	part transcript.Part,
) (transcript.Excerpt, error) {
	if m.ExcerptFn != nil {
		return m.ExcerptFn(ctx, key, part)
	}
	return transcript.Excerpt{}, transcript.ErrNotRecorded
}

func (m *Transcript) Follow(
	ctx context.Context,
	key transcript.Key,
	lines int,
) (transcript.Feed, error) {
	if m.FollowFn != nil {
		return m.FollowFn(ctx, key, lines)
	}
	return nil, transcript.ErrNotRecorded
}

func (m *Transcript) Resume(
	ctx context.Context,
	key transcript.Key,
) error {
	if m.ResumeFn != nil {
		return m.ResumeFn(ctx, key)
	}
	return transcript.ErrNotRecorded
}

func (m *Transcript) Close(
	ctx context.Context,
	key transcript.Key,
) {
	if m.CloseFn != nil {
		m.CloseFn(ctx, key)
	}
}

func (m *Transcript) NoteWriters(
	ctx context.Context,
	key transcript.Key,
	writers []domainRuntime.ProcessID,
) error {
	if m.NoteWritersFn != nil {
		return m.NoteWritersFn(ctx, key, writers)
	}
	return nil
}

func (m *Transcript) Rename(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if m.RenameFn != nil {
		return m.RenameFn(ctx, from, to)
	}
	return nil
}

func (m *Transcript) Remove(
	ctx context.Context,
	owner domain.Namespace,
) error {
	if m.RemoveFn != nil {
		return m.RemoveFn(ctx, owner)
	}
	return nil
}

func (m *Transcript) Shutdown(
	_ context.Context,
) error {
	return nil
}
