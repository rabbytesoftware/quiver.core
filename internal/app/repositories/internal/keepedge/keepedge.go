package keepedge

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

func KeepEdges(
	ctx context.Context,
	catalog Catalog,
	edges Edges,
) error {
	arrows, err := catalog.List(ctx, nil)
	if err != nil {
		return fmt.Errorf("edges from the catalog: %w", err)
	}
	failures := make([]error, 0, len(arrows))
	for _, arrow := range arrows {
		failures = append(failures, keepVersions(ctx, arrow.Versions, edges))
	}
	return errors.Join(failures...)
}

func keepVersions(
	ctx context.Context,
	versions []models.VersionView,
	edges Edges,
) error {
	failures := make([]error, 0, len(versions))
	for _, version := range versions {
		if err := edges.SyncDependencies(ctx, version.Namespace, &version.Metadata); err != nil {
			failures = append(failures, fmt.Errorf("edges of %s: %w", version.Namespace, err))
		}
	}
	return errors.Join(failures...)
}
