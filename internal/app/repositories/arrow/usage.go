package arrow

import (
	"context"
	"errors"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func (s *arrowService) MeasureUsage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	row, err := s.installedRow(ctx, ns)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure usage: %w", err)
	}
	usage, err := s.vault.Usage(ctx, row)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure usage %s: %w", row, err)
	}
	return usage, nil
}

func (s *arrowService) installedRow(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := s.store.ResolveCatalogued(ctx, ns)
	if err != nil {
		return "", err
	}
	arrow, err := s.axArrow.Get(ctx, row.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return "", fmt.Errorf("%s was forgotten: %w", row, apperrors.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", row, err)
	}
	if arrow.InstalledAt.IsZero() {
		return "", fmt.Errorf("%s is not installed: %w", row, apperrors.ErrStateViolation)
	}
	return row, nil
}
