package advance

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (a *advancer) NewestFitting(
	ctx context.Context,
	identity domain.Namespace,
	newest *domain.Arrow,
) (*domain.Arrow, error) {
	refusal := a.checkFit(ctx, identity, nil, newest)
	if refusal == nil {
		return newest, nil
	}
	if !errors.Is(refusal, apperrors.ErrExtensionNotAccepted) {
		return nil, refusal
	}
	older, err := a.releases.NewestAccepted(ctx, identity, newest.SelectorKind, a.fitting(identity, newest))
	if err != nil {
		return nil, apperrors.FromResolve(err)
	}
	if older == nil {
		return nil, refusal
	}
	return older, nil
}

func (a *advancer) fitting(
	identity domain.Namespace,
	current *domain.Arrow,
) func(
	ctx context.Context,
	arrow *domain.Arrow,
) (bool, error) {
	return func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error) {
		return isAccepted(a.checkFit(ctx, identity, current, arrow))
	}
}

func isAccepted(
	err error,
) (bool, error) {
	if errors.Is(err, apperrors.ErrExtensionNotAccepted) {
		return false, nil
	}
	return err == nil, err
}

func (a *advancer) fittingAhead(
	ctx context.Context,
	ns domain.Namespace,
	current domain.Arrow,
	ahead *domain.Available,
) (*domain.Available, error) {
	if ahead == nil || current.Extends == nil {
		return ahead, nil
	}
	current.Namespace = ns
	newer, err := a.releases.NewerAccepted(ctx, current, *ahead, a.fitting(ns, &current))
	if err != nil {
		return nil, fmt.Errorf("look for a release that fits: %w", apperrors.FromResolve(err))
	}
	if newer == nil {
		return nil, nil
	}
	release := releaseOf(newer)
	return &release, nil
}

func releaseOf(
	arrow *domain.Arrow,
) domain.Available {
	return domain.Available{Ref: arrow.Resolved.Ref, Commit: arrow.Resolved.Commit}
}

func (a *advancer) NewestAccepted(
	ctx context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (*domain.Arrow, error) {
	row, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return nil, fmt.Errorf("newest release of %s that fits: %w", ns, apperrors.FromRead(err))
	}
	newest, err := a.releases.NewestAccepted(ctx, ns, row.SelectorKind, asking(accepts))
	if err == nil && newest == nil && row.Available != nil {
		row.Namespace = ns
		newest, err = a.releases.NewerAccepted(ctx, row, *row.Available, asking(accepts))
	}
	if err != nil {
		return nil, fmt.Errorf("newest release that fits: %w", apperrors.FromResolve(err))
	}
	return newest, nil
}

func asking(
	accepts func(extension domain.Arrow) bool,
) func(
	ctx context.Context,
	arrow *domain.Arrow,
) (bool, error) {
	return func(
		_ context.Context,
		arrow *domain.Arrow,
	) (bool, error) {
		return accepts(*arrow), nil
	}
}
