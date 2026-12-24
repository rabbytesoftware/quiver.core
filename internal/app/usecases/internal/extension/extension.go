package extension

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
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
	seen, err := acceptedRows(ctx, library, parents, rows)
	if err != nil {
		return nil, nil, err
	}
	return acceptedHits(parents, q.ExtensionType, hits), seen, nil
}

func acceptedHits(
	parents []domain.Arrow,
	extensionType string,
	hits []models.CatalogHit,
) (accepted []models.CatalogHit) {
	for _, hit := range hits {
		fitting := fittingVersions(parents, extensionType, hit.Versions)
		if len(fitting) == 0 {
			continue
		}
		hit.Metadata, hit.Versions, hit.Refs = fitting[0], fitting, refsOf(fitting)
		accepted = append(accepted, hit)
	}
	return accepted
}

func fittingVersions(
	parents []domain.Arrow,
	extensionType string,
	versions []domain.Arrow,
) (fitting []domain.Arrow) {
	for _, version := range versions {
		isAskedFor := extensionType == "" || (version.Extends != nil && version.Extends.Type == extensionType)
		if !isAskedFor || !fits(parents, version) {
			continue
		}
		fitting = append(fitting, version)
	}
	return fitting
}

func refsOf(
	versions []domain.Arrow,
) (refs []string) {
	for _, version := range versions {
		refs = append(refs, version.Namespace.Ref())
	}
	return refs
}

func acceptedRows(
	ctx context.Context,
	library Library,
	parents []domain.Arrow,
	rows []vault.IndexRow,
) (accepted []vault.IndexRow, err error) {
	for _, row := range rows {
		isShown, err := isAcceptedRow(ctx, library, parents, row)
		if err != nil {
			return nil, err
		}
		if !isShown {
			continue
		}
		accepted = append(accepted, row)
	}
	return accepted, nil
}

func isAcceptedRow(
	ctx context.Context,
	library Library,
	parents []domain.Arrow,
	row vault.IndexRow,
) (bool, error) {
	held, isHeld := library.HeldManifest(ctx, row.Namespace.WithRef(row.Ref))
	if !isHeld || !fits(parents, *held) {
		return false, nil
	}
	versions, err := library.Versions(ctx, row.Namespace)
	if err != nil {
		return false, fmt.Errorf("versions of %s: %w", row.Namespace, err)
	}
	return !isRefused(parents, row.Meta.Extends, versions), nil
}

func isRefused(
	parents []domain.Arrow,
	parent domain.Namespace,
	versions []domain.Arrow,
) (refused bool) {
	for _, version := range versions {
		isExtension := version.Extends != nil && version.Extends.Arrow == parent
		if isExtension && fits(parents, version) {
			return false
		}
		refused = refused || isExtension
	}
	return refused
}

func fits(
	parents []domain.Arrow,
	extension domain.Arrow,
) bool {
	return len(extensionfit.ClosestFit(parents, extension, domain.CurrentOS())) == 0
}
