package order

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func IsCatalogued(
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

func Catalogued(
	ctx context.Context,
	arrow Arrow,
	declared domain.Namespace,
) (domain.Namespace, error) {
	identity, err := arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return declared, nil
	}
	if err != nil {
		return "", fmt.Errorf("find %s in the catalog: %w", declared, err)
	}
	return identity, nil
}
