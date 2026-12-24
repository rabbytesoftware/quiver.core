package lookup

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

func Arrow(
	axArrow asynx.Asynx[domain.Arrow],
) func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
	return func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return arrow(ctx, axArrow, ns)
	}
}

func arrow(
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

func Dependents(
	g graph.Graph,
) runtime.HasDependentsFn {
	return func(ctx context.Context, ns domain.Namespace) (bool, error) {
		return g.HasDependents(ctx, ns, domain.Namespace(""))
	}
}

func Catalog(
	cat repoarrow.Arrow,
) func(ctx context.Context) ([]models.ArrowView, error) {
	return func(ctx context.Context) ([]models.ArrowView, error) {
		return cat.List(ctx, nil)
	}
}

func Known(
	cat repoarrow.Arrow,
) discovery.KnownFn {
	return func(ctx context.Context, ns domain.Namespace) (bool, error) {
		return known(ctx, cat, ns)
	}
}

func known(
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

func Parents(
	cat repoarrow.Arrow,
) discovery.ParentsFn {
	return func(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error) {
		return parents(ctx, cat, parent)
	}
}

func parents(
	ctx context.Context,
	cat repoarrow.Arrow,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	versions, err := cat.ParentVersions(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("versions of %s: %w", parent, err)
	}
	if len(versions) > 0 {
		return versions, nil
	}
	resolved, err := cat.ResolveManifest(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", parent, err)
	}
	version := *resolved
	version.Namespace = parent
	return []domain.Arrow{version}, nil
}
