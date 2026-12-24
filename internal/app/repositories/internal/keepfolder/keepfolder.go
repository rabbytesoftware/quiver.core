package keepfolder

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func KeepFolder(
	ctx context.Context,
	catalog Catalog,
	runs Runs,
	folders Folders,
) error {
	arrows, err := catalog.List(ctx, nil)
	if err != nil {
		return fmt.Errorf("folders of the catalog: %w", err)
	}
	rows := []domain.Namespace{}
	for _, arrow := range arrows {
		used, err := usedVersions(ctx, arrow.Versions, runs)
		if err != nil {
			return err
		}
		rows = append(rows, used...)
	}
	return folders.KeepFolders(ctx, rows)
}

func usedVersions(
	ctx context.Context,
	versions []models.VersionView,
	runs Runs,
) ([]domain.Namespace, error) {
	used := make([]domain.Namespace, 0, len(versions))
	for _, version := range versions {
		run, err := runs.GetRuntime(ctx, version.Namespace)
		if err != nil {
			return nil, fmt.Errorf("what ran of %s: %w", version.Namespace, err)
		}
		if run == nil {
			continue
		}
		used = append(used, version.Namespace)
	}
	return used, nil
}
