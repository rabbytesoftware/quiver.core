package shelf

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/ownership"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/yielding"
)

type Names interface {
	Yield(
		ctx context.Context,
		workdir string,
	) error
	Regain(
		ctx context.Context,
		workdir string,
		from []string,
	) error
	Settle(
		ctx context.Context,
		workdir string,
	) error
}

func (s *shelf) Yield(
	ctx context.Context,
	workdir string,
) error {
	l, owner, err := s.ownerOf(workdir)
	if err != nil {
		return fmt.Errorf("shelf: yield %s: %w", workdir, err)
	}
	if err := s.yielding().SetAside(ctx, l, owner); err != nil {
		return fmt.Errorf("shelf: yield %s: %w", workdir, err)
	}
	return nil
}

func (s *shelf) Regain(
	ctx context.Context,
	workdir string,
	from []string,
) error {
	l, owner, err := s.ownerOf(workdir)
	if err != nil {
		return fmt.Errorf("shelf: regain %s: %w", workdir, err)
	}
	claims := make([]models.Claim, len(from))
	for i, folder := range from {
		clean := filepath.Clean(folder)
		claims[i] = models.WorkdirClaim(ownership.WorkdirOwner(l.Namespaces, clean), clean)
	}
	if err := s.yielding().GiveBack(ctx, l, owner.Workdir, claims); err != nil {
		return fmt.Errorf("shelf: regain %s: %w", workdir, err)
	}
	return nil
}

func (s *shelf) Settle(
	ctx context.Context,
	workdir string,
) error {
	if err := s.Regain(ctx, workdir, nil); err != nil {
		return err
	}
	if err := yielding.Forget(workdir); err != nil {
		return fmt.Errorf("shelf: settle %s: %w", workdir, err)
	}
	return nil
}

func (s *shelf) yielding() *yielding.Yielding {
	return yielding.New(s.platform.Claimants, s.platform.Folders, s.host.Rename)
}

func (s *shelf) ownerOf(
	workdir string,
) (l models.Layout, owner models.Claim, err error) {
	l, err = s.host.Layout()
	if err != nil {
		return models.Layout{}, models.Claim{}, err
	}
	clean := filepath.Clean(workdir)
	bare := ownership.WorkdirOwner(l.Namespaces, clean)
	if bare == "" {
		return models.Layout{}, models.Claim{}, ErrNotAWorkdir
	}
	return l, models.WorkdirClaim(bare, clean), nil
}
