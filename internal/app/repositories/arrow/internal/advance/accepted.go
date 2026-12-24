package advance

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func NewestFitting(
	ctx context.Context,
	releases arrowstore.Releases,
	check FitCheck,
	identity domain.Namespace,
	newest *domain.Arrow,
) (*domain.Arrow, error) {
	refusal := check(ctx, identity, nil, newest)
	if refusal == nil {
		return newest, nil
	}
	if !errors.Is(refusal, apperrors.ErrExtensionNotAccepted) {
		return nil, refusal
	}
	older, err := releases.NewestAccepted(ctx, identity, newest.SelectorKind, fitting(check, identity, newest))
	if err != nil {
		return nil, MapResolveErr(err)
	}
	if older == nil {
		return nil, refusal
	}
	if err := releases.CacheRelease(ctx, identity, releaseOf(older)); err != nil {
		return nil, MapResolveErr(err)
	}
	return older, nil
}

func fitting(
	check FitCheck,
	identity domain.Namespace,
	newest *domain.Arrow,
) arrowstore.AcceptFunc {
	return func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error) {
		return isAccepted(check(ctx, identity, newest, arrow))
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

func releaseOf(
	arrow *domain.Arrow,
) domain.Available {
	return domain.Available{Ref: arrow.Resolved.Ref, Commit: arrow.Resolved.Commit}
}

func (a *advancer) AdvanceToAccepted(
	ctx context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (bool, error) {
	row, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return false, fmt.Errorf("advance %s to a release that fits: %w", ns, MapGetErr(err))
	}
	newest, err := a.store.NewestAccepted(ctx, ns, row.SelectorKind, asking(accepts))
	if err != nil {
		return false, fmt.Errorf("advance to a release that fits: %w", MapResolveErr(err))
	}
	if newest == nil {
		return false, nil
	}
	if releaseOf(newest) != releaseOf(&row) {
		err = a.Advance(ctx, ns, releaseOf(newest))
	}
	if err != nil {
		return false, err
	}
	return true, a.recordNewer(ctx, ns, newest)
}

func asking(
	accepts func(extension domain.Arrow) bool,
) arrowstore.AcceptFunc {
	return func(
		_ context.Context,
		arrow *domain.Arrow,
	) (bool, error) {
		return accepts(*arrow), nil
	}
}

func (a *advancer) recordNewer(
	ctx context.Context,
	ns domain.Namespace,
	chosen *domain.Arrow,
) error {
	_, _, err := a.RecordAvailable(ctx, ns, func(current domain.Arrow) (*domain.Available, bool, error) {
		return chosen.Available, releaseOf(&current) == releaseOf(chosen), nil
	})
	return mapSendErr("record what is ahead of", ns, err)
}
