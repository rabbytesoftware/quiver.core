package deps

import (
	"context"
	"fmt"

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
		needs[i] = d.cataloguedOr(ctx, entry.Namespace)
	}
	return needs, nil
}

func (o *installOrders) cataloguedOr(
	ctx context.Context,
	declared domain.Namespace,
) domain.Namespace {
	identity, err := o.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return declared
	}
	return identity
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
