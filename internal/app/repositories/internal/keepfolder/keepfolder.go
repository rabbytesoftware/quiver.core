package keepfolder

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	rows, err := catalog.ListRows(ctx)
	if err != nil {
		return fmt.Errorf("rows of the catalog: %w", err)
	}
	versions := []models.VersionView{}
	for _, arrow := range arrows {
		versions = append(versions, arrow.Versions...)
	}
	found := evidenceOf(ctx, versions, rows, runs)
	return errors.Join(
		folders.KeepFolders(ctx, found.used, found.unknown),
		folders.FinishRemovals(ctx, rows),
	)
}

func evidenceOf(
	ctx context.Context,
	versions []models.VersionView,
	rows []domain.Namespace,
	runs Runs,
) evidence {
	found := evidence{}
	for _, version := range versions {
		found.add(ctx, version, rows, runs)
	}
	found.unknown = append(found.unknown, unreadable(versions, rows)...)
	return found
}

func unreadable(
	versions []models.VersionView,
	rows []domain.Namespace,
) []domain.Namespace {
	readable := make([]domain.Namespace, len(versions))
	for i, version := range versions {
		readable[i] = version.Namespace
	}
	isReadable := func(row domain.Namespace) bool { return slices.Contains(readable, row) }
	return slices.DeleteFunc(slices.Clone(rows), isReadable)
}
