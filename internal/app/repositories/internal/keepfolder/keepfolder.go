package keepfolder

import (
	"context"
	"errors"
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
	versions := []models.VersionView{}
	for _, arrow := range arrows {
		versions = append(versions, arrow.Versions...)
	}
	rows := make([]domain.Namespace, len(versions))
	for i, version := range versions {
		rows[i] = version.Namespace
	}
	ran := ranVersions(ctx, versions, rows, runs)
	return errors.Join(
		folders.KeepFolders(ctx, ran.used, ran.unknown),
		folders.FinishRemovals(ctx, rows),
	)
}

func ranVersions(
	ctx context.Context,
	versions []models.VersionView,
	rows []domain.Namespace,
	runs Runs,
) evidence {
	found := evidence{}
	for _, version := range versions {
		found.add(ctx, version, rows, runs)
	}
	return found
}
