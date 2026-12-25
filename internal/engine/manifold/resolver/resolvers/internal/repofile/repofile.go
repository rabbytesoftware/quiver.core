package repofile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile/internal/scratch"
)

type RepoFile interface {
	Read(
		ctx context.Context,
		url string,
		ref string,
		paths []string,
		timeout time.Duration,
	) (content []byte, path string, err error)
}

type repoFile struct {
	folder string
	limits Limits
	slots  chan struct{}
}

func New(
	folder string,
	limits Limits,
) RepoFile {
	return &repoFile{folder: folder, limits: limits, slots: make(chan struct{}, limits.AtOnce)}
}

func Sweep(
	folder string,
) error {
	return scratch.Sweep(folder)
}

func (r *repoFile) Read(
	ctx context.Context,
	url string,
	ref string,
	paths []string,
	timeout time.Duration,
) (content []byte, path string, err error) {
	select {
	case r.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, "", fmt.Errorf("repofile: %w", ctx.Err())
	}
	defer func() { <-r.slots }()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	room, err := scratch.New(r.folder, r.limits.Repository, ctx.Err)
	if err != nil {
		return nil, "", fmt.Errorf("repofile: %w", err)
	}
	defer remove(ctx, room)

	content, path, err = readFirst(ctx, &source{remote: &remote{url: url}, room: room, limit: r.limits.File}, ref, paths)
	if errors.Is(err, scratch.ErrFull) {
		return nil, "", fmt.Errorf("%w: %w", ErrTooLarge, err)
	}
	if err != nil {
		return nil, "", fmt.Errorf("repofile: %w", err)
	}
	return content, path, nil
}

func remove(
	ctx context.Context,
	room scratch.Scratch,
) {
	if err := room.Remove(); err != nil {
		slog.WarnContext(ctx, "repofile: remove what was fetched", "err", err)
	}
}

func readFirst(
	ctx context.Context,
	from *source,
	ref string,
	paths []string,
) ([]byte, string, error) {
	if err := from.snapshot(ctx, ref); err != nil {
		return nil, "", err
	}
	tree, err := from.tree()
	if err != nil {
		return nil, "", err
	}
	for _, path := range paths {
		content, err := follow(ctx, tree, path, from.file)
		if !errors.Is(err, ErrNoFile) {
			return content, path, err
		}
	}
	return nil, "", fmt.Errorf("%w: none of %v", ErrNoFile, paths)
}
