package deps

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (d *deps) Needs(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	plan, err := d.graph.Resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("what %s needs: %w", ns, err)
	}
	needs := make([]domain.Namespace, len(plan))
	for i, entry := range plan {
		needs[i], err = d.cataloguedOr(ctx, entry.Namespace)
		if err != nil {
			return nil, fmt.Errorf("what %s needs: %w", ns, err)
		}
	}
	return needs, nil
}

func (o *installOrders) cataloguedOr(
	ctx context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	identity, err := o.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return declared, nil
	}
	if err != nil {
		return "", fmt.Errorf("find %s in the catalog: %w", declared, err)
	}
	return identity, nil
}

func isCatalogued(
	ctx context.Context,
	arrow Arrow,
	declared domain.Namespace,
) (bool, error) {
	if declared.Ref() == "" {
		return false, nil
	}
	exists, err := arrow.Exists(ctx, declared)
	if err != nil {
		return false, fmt.Errorf("check dep %s: %w", declared, err)
	}
	return exists, nil
}
