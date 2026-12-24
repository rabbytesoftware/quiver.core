package usecases

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const extensionsReadAtMost = 500

func (s *searchUsecase) extensionRows(
	ctx context.Context,
	q vault.IndexQuery,
) ([]vault.IndexRow, error) {
	q.Limit = extensionsReadAtMost
	rows, err := s.vault.SearchArrows(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("vault: %w", err)
	}
	parents, err := s.arrows.ParentVersions(ctx, q.Extends)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", q.Extends, err)
	}
	return slices.DeleteFunc(rows, func(row vault.IndexRow) bool {
		return !s.isAccepted(ctx, parents, row)
	}), nil
}

func (s *searchUsecase) isAccepted(
	ctx context.Context,
	parents []domain.Arrow,
	row vault.IndexRow,
) bool {
	extension, held := s.arrows.HeldManifest(ctx, row.Namespace.WithRef(row.Ref))
	if !held {
		return false
	}
	return len(extensionfit.ClosestFit(parents, *extension, domain.CurrentOS())) == 0
}
