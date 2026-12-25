package advance

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type FitCheck func(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	brought *domain.Arrow,
) error

func (a *advancer) RequireAccepted(
	ctx context.Context,
	ns domain.Namespace,
	brought *domain.Arrow,
) error {
	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("read %s: %w", ns, apperrors.FromRead(err))
	}
	return a.checkAgainst(ctx, ns, current, brought)
}

func (a *advancer) checkStaged(
	ctx context.Context,
	ns domain.Namespace,
	target manifest.Fetched,
) error {
	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("read %s: %w", ns, apperrors.FromRead(err))
	}
	installed := domain.Available{Ref: current.Resolved.Ref, Commit: current.Resolved.Commit}
	if target.Release == installed {
		return nil
	}
	return a.checkAgainst(ctx, ns, current, target.Arrow)
}

func (a *advancer) checkAgainst(
	ctx context.Context,
	ns domain.Namespace,
	current domain.Arrow,
	brought *domain.Arrow,
) error {
	if sameManifest(&current, brought) {
		return nil
	}
	return a.checkFit(ctx, ns, &current, brought)
}
