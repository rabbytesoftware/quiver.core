package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (d *deps) Needs(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	found := []domain.Namespace{ns}
	for next := 0; next < len(found); next++ {
		needs, err := d.storedNeeds(ctx, found[next])
		if err != nil {
			return nil, fmt.Errorf("what %s needs: %w", ns, err)
		}
		found = append(found, slices.DeleteFunc(needs, func(
			need domain.Namespace,
		) bool {
			return slices.Contains(found, need)
		})...)
	}
	return found[1:], nil
}

func (d *deps) storedNeeds(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	needs, err := d.graph.StoredNeeds(ctx, ns)
	if err != nil {
		return nil, err
	}
	for i, declared := range needs {
		needs[i], err = d.cataloguedOr(ctx, declared)
		if err != nil {
			return nil, err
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
