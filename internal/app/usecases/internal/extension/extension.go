package extension

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const readAtMost = 500

func Find(
	ctx context.Context,
	library Library,
	index Index,
	q models.SearchQuery,
) ([]models.CatalogHit, []vault.IndexRow, error) {
	parents, err := library.ParentVersions(ctx, q.Extends)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", q.Extends, err)
	}
	q.Limit = readAtMost
	hits, err := library.Search(ctx, q)
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: %w", err)
	}
	rows, err := index.SearchArrows(ctx, vault.IndexQuery(q))
	if err != nil {
		return nil, nil, fmt.Errorf("vault: %w", err)
	}
	return AcceptedHits(parents, hits), AcceptedRows(ctx, library, parents, notAmong(hits, rows)), nil
}

func notAmong(
	hits []models.CatalogHit,
	rows []vault.IndexRow,
) []vault.IndexRow {
	return slices.DeleteFunc(slices.Clone(rows), func(row vault.IndexRow) bool {
		return slices.ContainsFunc(hits, func(hit models.CatalogHit) bool { return hit.Namespace == row.Namespace })
	})
}
