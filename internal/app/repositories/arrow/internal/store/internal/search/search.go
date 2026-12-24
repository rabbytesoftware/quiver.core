package search

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func Search(
	ctx context.Context,
	db storage.Store,
	q models.SearchQuery,
) ([]models.CatalogHit, error) {
	vms, err := db.Search(ctx, storage.Query{
		Text:  q.Text,
		OS:    q.OS,
		Limit: q.Limit,

		Extends:       q.Extends,
		ExtensionType: q.ExtensionType,
	})
	if err != nil {
		return nil, fmt.Errorf("reader search: %w", err)
	}

	hits := make([]models.CatalogHit, 0, len(vms))
	for _, vm := range vms {
		hits = append(hits, models.CatalogHit{
			Namespace:  vm.Namespace,
			Metadata:   vm.Metadata,
			Versions:   versionsOf(vm.Versions),
			Refs:       refsOf(vm.Versions),
			Provenance: vm.Provenance,
		})
	}
	return hits, nil
}

func versionsOf(
	stored []storage.VersionRef,
) []domain.Arrow {
	versions := make([]domain.Arrow, len(stored))
	for i, version := range stored {
		versions[i] = version.Metadata
	}
	return versions
}

func refsOf(
	versions []storage.VersionRef,
) []string {
	refs := make([]string, 0, len(versions))
	for _, vr := range versions {
		refs = append(refs, vr.Namespace.Ref())
	}
	return refs
}
