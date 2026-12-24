package mocks

import (
	"context"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

type Transcript struct {
	OpenFn func(
		ctx context.Context,
		key transcript.Key,
	) (*os.File, error)
	TailFn func(
		ctx context.Context,
		key transcript.Key,
		lines int,
	) (transcript.Excerpt, error)
	FollowFn func(
		ctx context.Context,
		key transcript.Key,
		lines int,
	) (transcript.Feed, error)
	WatchFn func(
		ctx context.Context,
		key transcript.Key,
	) error
	CloseFn func(
		ctx context.Context,
		key transcript.Key,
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
) (*os.File, error) {
	if m.OpenFn != nil {
		return m.OpenFn(ctx, key)
	}
	return nil, nil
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

func (m *Transcript) Watch(
	ctx context.Context,
	key transcript.Key,
) error {
	if m.WatchFn != nil {
		return m.WatchFn(ctx, key)
	}
	return transcript.ErrNotRecorded
}

func (m *Transcript) Close(
	ctx context.Context,
	key transcript.Key,
) error {
	if m.CloseFn != nil {
		return m.CloseFn(ctx, key)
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
