package repofile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"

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
	limit  int64
	slots  chan struct{}
}

func New(
	folder string,
	limit int64,
	atOnce int,
) RepoFile {
	return &repoFile{folder: folder, limit: limit, slots: make(chan struct{}, atOnce)}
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

	room, err := scratch.New(r.folder, r.limit, ctx.Err)
	if err != nil {
		return nil, "", fmt.Errorf("repofile: %w", err)
	}
	defer remove(ctx, room)

	content, path, err = readInto(ctx, room, &remote{url: url}, ref, paths)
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
	room *scratch.Scratch,
) {
	if err := room.Remove(); err != nil {
		slog.WarnContext(ctx, "repofile: remove what was fetched", "err", err)
	}
}

func readInto(
	ctx context.Context,
	room *scratch.Scratch,
	from *remote,
	ref string,
	paths []string,
) ([]byte, string, error) {
	var commit plumbing.Hash
	err := from.fetch(ctx, room, func(
		offer *packp.AdvRefs,
	) (*packp.UploadPackRequest, error) {
		found, err := commitOf(offer, ref)
		if err != nil {
			return nil, err
		}
		commit = found
		return snapshotRequest(offer, found)
	})
	if err != nil {
		return nil, "", err
	}

	path, blob, err := find(room, commit, paths)
	if err != nil {
		return nil, "", err
	}
	if room.HasEncodedObject(blob) != nil {
		err = from.fetch(ctx, room, func(
			offer *packp.AdvRefs,
		) (*packp.UploadPackRequest, error) {
			return requestFor(offer, blob), nil
		})
	}
	if err != nil {
		return nil, "", err
	}
	content, err := contentOf(room, blob)
	return content, path, err
}

func snapshotRequest(
	offer *packp.AdvRefs,
	commit plumbing.Hash,
) (*packp.UploadPackRequest, error) {
	request := requestFor(offer, commit)
	request.Depth = packp.DepthCommits(1)
	if err := request.Capabilities.Set(capability.Shallow); err != nil {
		return nil, err
	}
	if !servesSingleFiles(offer.Capabilities) {
		return request, nil
	}
	request.Filter = packp.FilterBlobNone()
	return request, request.Capabilities.Set(capability.Filter)
}

func servesSingleFiles(
	offered *capability.List,
) bool {
	return offered.Supports(capability.Filter) && offered.Supports(capability.AllowReachableSHA1InWant)
}

func requestFor(
	offer *packp.AdvRefs,
	object plumbing.Hash,
) *packp.UploadPackRequest {
	request := packp.NewUploadPackRequestFromCapabilities(offer.Capabilities)
	request.Wants = []plumbing.Hash{object}
	return request
}

func find(
	room *scratch.Scratch,
	commit plumbing.Hash,
	paths []string,
) (string, plumbing.Hash, error) {
	at, err := object.GetCommit(room, commit)
	if err != nil {
		return "", plumbing.ZeroHash, err
	}
	tree, err := at.Tree()
	if err != nil {
		return "", plumbing.ZeroHash, err
	}
	for _, path := range paths {
		entry, err := tree.FindEntry(path)
		if err == nil && entry.Mode.IsFile() {
			return path, entry.Hash, nil
		}
	}
	return "", plumbing.ZeroHash, fmt.Errorf("%w: none of %v", ErrNoFile, paths)
}

func contentOf(
	room *scratch.Scratch,
	blob plumbing.Hash,
) (content []byte, err error) {
	stored, err := object.GetBlob(room, blob)
	if err != nil {
		return nil, err
	}
	reader, err := stored.Reader()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	return io.ReadAll(reader)
}
