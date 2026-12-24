package extension

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const readAtMost = 500

func Find(
	ctx context.Context,
	library Library,
	manifests Manifests,
	index Index,
	q models.SearchQuery,
) (Found, error) {
	parents, err := manifests.ParentVersions(ctx, q.Extends)
	if err != nil {
		return Found{}, fmt.Errorf("read %s: %w", q.Extends, err)
	}
	q.Limit = readAtMost
	hits, err := library.Search(ctx, q)
	if err != nil {
		return Found{}, fmt.Errorf("catalog: %w", err)
	}
	rows, err := index.SearchArrows(ctx, vault.IndexQuery(q))
	if err != nil {
		return Found{}, fmt.Errorf("vault: %w", err)
	}
	platform := cmp.Or(q.OS, domain.CurrentOS())
	seen := acceptedRows(ctx, manifests, parents, platform, rows)
	installed, err := installedOf(ctx, library, seen)
	if err != nil {
		return Found{}, err
	}
	return Found{Hits: acceptedHits(parents, platform, q, hits), Rows: seen, Installed: installed}, nil
}

func acceptedHits(
	parents []domain.Arrow,
	platform domain.OS,
	q models.SearchQuery,
	hits []models.CatalogHit,
) (accepted []models.CatalogHit) {
	for _, hit := range hits {
		fitting := fittingVersions(parents, platform, q, hit.Versions)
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
	platform domain.OS,
	q models.SearchQuery,
	versions []domain.Arrow,
) (fitting []domain.Arrow) {
	for _, version := range versions {
		if !isAskedFor(q, version) || !fits(parents, version, platform) {
			continue
		}
		fitting = append(fitting, version)
	}
	return fitting
}

func isAskedFor(
	q models.SearchQuery,
	version domain.Arrow,
) bool {
	hasType := q.ExtensionType == "" || (version.Extends != nil && version.Extends.Type == q.ExtensionType)
	runsThere := q.OS == "" || slices.Contains(version.CompatibleOS(), q.OS)
	return hasType && runsThere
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
	manifests Manifests,
	parents []domain.Arrow,
	platform domain.OS,
	rows []vault.IndexRow,
) (accepted []vault.IndexRow) {
	for _, row := range rows {
		held, isHeld := manifests.HeldManifest(ctx, row.Namespace.WithRef(row.Ref))
		if !isHeld || !fits(parents, *held, platform) {
			continue
		}
		accepted = append(accepted, row)
	}
	return accepted
}

func installedOf(
	ctx context.Context,
	library Library,
	rows []vault.IndexRow,
) (installed []domain.Namespace, err error) {
	for _, row := range rows {
		versions, err := library.Versions(ctx, row.Namespace)
		if err != nil {
			return nil, fmt.Errorf("versions of %s: %w", row.Namespace, err)
		}
		if len(versions) == 0 {
			continue
		}
		installed = append(installed, row.Namespace)
	}
	return installed, nil
}

func fits(
	parents []domain.Arrow,
	extension domain.Arrow,
	platform domain.OS,
) bool {
	return len(extensionfit.ClosestFit(parents, extension, platform)) == 0
}
