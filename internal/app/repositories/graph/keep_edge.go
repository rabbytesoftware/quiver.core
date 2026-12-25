package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

func KeepEdge(
	ctx context.Context,
	catalog EdgeCatalog,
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
		failures = append(failures, keepVersion(ctx, version, edges))
	}
	return errors.Join(failures...)
}

func keepVersion(
	ctx context.Context,
	version models.VersionView,
	edges Edges,
) error {
	if err := edges.SyncDependencies(ctx, version.Namespace, &version.Metadata); err != nil {
		return fmt.Errorf("edges of %s: %w", version.Namespace, err)
	}
	return nil
}
