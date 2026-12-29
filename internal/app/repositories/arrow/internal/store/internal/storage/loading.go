package storage

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	folderStart = "/"
	folderEnd   = "0"
)

func (s *storageService) FindRepository(
	ctx context.Context,
	repository string,
) ([]domain.Arrow, error) {
	var rows []arrowVersionRow
	err := s.db.WithContext(ctx).
		Where("namespace = ? OR (namespace > ? AND namespace < ?)", repository, repository+folderStart, repository+folderEnd).
		Order("namespace").
		Order("ref").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("storage: load repository: %w", err)
	}

	arrows := make([]domain.Arrow, 0, len(rows))
	for _, row := range rows {
		arrow, err := unmarshalArrow(row.Manifest)
		if err != nil {
			return nil, err
		}
		arrows = append(arrows, *arrow)
	}
	return arrows, nil
}

func (s *storageService) loadVersionRows(
	ctx context.Context,
	namespaces []string,
) (rows []arrowVersionRow, err error) {
	q := s.db.WithContext(ctx).Order("namespace").Order(versionOrder)
	if namespaces != nil {
		q = q.Where("namespace IN ?", namespaces)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("storage: load versions: %w", err)
	}
	return rows, nil
}

func readableVersions(
	ctx context.Context,
	rows []arrowVersionRow,
) map[string][]VersionRef {
	grouped := make(map[string][]VersionRef, len(rows))
	for _, row := range rows {
		version, isReadable := readableVersion(ctx, row)
		if !isReadable {
			continue
		}
		grouped[row.Namespace] = append(grouped[row.Namespace], version)
	}
	return grouped
}

func readableVersion(
	ctx context.Context,
	row arrowVersionRow,
) (version VersionRef, isReadable bool) {
	version, err := versionOf(row)
	if err != nil {
		slog.WarnContext(ctx, "storage: a row of the catalog can't be read, it is left out", "ns", rowName(row), "err", err)
	}
	return version, err == nil
}

func rowName(
	row arrowVersionRow,
) domain.Namespace {
	bare := domain.Namespace(row.Namespace)
	if row.Ref == "" {
		return bare
	}
	return bare.WithRef(row.Ref)
}

func versionOf(
	row arrowVersionRow,
) (VersionRef, error) {
	arrow, err := unmarshalArrow(row.Manifest)
	if err != nil {
		return VersionRef{}, err
	}
	return VersionRef{
		Namespace:          arrow.Namespace,
		Metadata:           *arrow,
		LastVersionCheckAt: time.Unix(row.LastVersionCheckAt, 0).UTC(),
	}, nil
}
