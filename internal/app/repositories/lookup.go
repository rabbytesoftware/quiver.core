package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func arrowIn(
	axArrow asynx.Asynx[domain.Arrow],
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		return aggregate(ctx, axArrow, ns)
	}
}

func aggregate(
	ctx context.Context,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
) (*domain.Arrow, error) {
	got, err := axArrow.Get(ctx, ns.String())
	if err != nil {
		return nil, err
	}
	return &got, nil
}

func dependentsIn(
	g graph.Graph,
) runtime.HasDependentsFn {
	return func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error) {
		return g.HasDependents(ctx, ns, domain.Namespace(""))
	}
}

func everyArrowIn(
	cat repoarrow.Arrow,
) func(
	ctx context.Context,
) ([]models.ArrowView, error) {
	return func(
		ctx context.Context,
	) ([]models.ArrowView, error) {
		return cat.List(ctx, nil)
	}
}

func knownTo(
	cat repoarrow.Arrow,
) discovery.KnownFn {
	return func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error) {
		return isCatalogued(ctx, cat, ns)
	}
}

func isCatalogued(
	ctx context.Context,
	cat repoarrow.Arrow,
	ns domain.Namespace,
) (bool, error) {
	_, err := cat.Get(ctx, ns)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	return false, fmt.Errorf("catalog has %s: %w", ns, err)
}
