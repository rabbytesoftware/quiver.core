package repofile

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile/internal/scratch"
)

type source struct {
	remote *remote
	room   scratch.Scratch
	limit  int64
	commit plumbing.Hash
}

func (s *source) snapshot(
	ctx context.Context,
	ref string,
) error {
	return s.remote.fetch(ctx, s.room, func(
		offer *packp.AdvRefs,
	) (*packp.UploadPackRequest, error) {
		return s.choose(offer, ref)
	})
}

func (s *source) choose(
	offer *packp.AdvRefs,
	ref string,
) (*packp.UploadPackRequest, error) {
	commit, err := commitOf(offer, ref)
	if err != nil {
		return nil, err
	}
	s.commit = commit
	return withoutFiles(offer, commit)
}

func (s *source) tree() (*object.Tree, error) {
	commit, err := object.GetCommit(s.room, s.commit)
	if err != nil {
		return nil, err
	}
	return commit.Tree()
}

func (s *source) file(
	ctx context.Context,
	blob plumbing.Hash,
) ([]byte, error) {
	if s.room.HasEncodedObject(blob) == nil {
		return s.stored(blob)
	}
	if err := s.bring(ctx, blob); err != nil {
		return nil, err
	}
	return s.stored(blob)
}

func (s *source) bring(
	ctx context.Context,
	blob plumbing.Hash,
) error {
	alone := s.remote.fetch(ctx, s.room, func(
		offer *packp.AdvRefs,
	) (*packp.UploadPackRequest, error) {
		return requestFor(offer, blob), nil
	})
	if alone == nil || ctx.Err() != nil || errors.Is(alone, scratch.ErrFull) || isHostFailure(alone) {
		return alone
	}
	whole := s.remote.fetch(ctx, s.room, func(
		offer *packp.AdvRefs,
	) (*packp.UploadPackRequest, error) {
		return withFiles(offer, s.commit)
	})
	if whole != nil {
		return errors.Join(alone, whole)
	}
	return nil
}

func (s *source) stored(
	blob plumbing.Hash,
) (content []byte, err error) {
	size, err := s.room.EncodedObjectSize(blob)
	if err != nil {
		return nil, err
	}
	if size > s.limit {
		return nil, fmt.Errorf("%w: %d bytes, %d at most", ErrFileTooLarge, size, s.limit)
	}
	stored, err := object.GetBlob(s.room, blob)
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
