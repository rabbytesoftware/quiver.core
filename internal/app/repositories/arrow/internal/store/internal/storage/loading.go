package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	versionOrder = "user_installed DESC, installed_at DESC, ref DESC"
	folderStart  = "/"
	folderEnd    = "0"
)

func loadVersions(
	db *gormdb.DB,
	namespaces []string,
) (map[string][]VersionRef, error) {
	rows, err := loadVersionRows(db, namespaces)
	if err != nil {
		return nil, err
	}
	grouped := make(map[string][]VersionRef, len(rows))
	for _, row := range rows {
		version, err := versionOf(row)
		if err != nil {
			return nil, err
		}
		grouped[row.Namespace] = append(grouped[row.Namespace], version)
	}
	return grouped, nil
}

func loadVersionRows(
	db *gormdb.DB,
	namespaces []string,
) (rows []arrowVersionRow, err error) {
	q := db.Order("namespace").Order(versionOrder)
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

func loadRowNames(
	db *gormdb.DB,
) ([]domain.Namespace, error) {
	rows := []arrowVersionRow{}
	err := db.Select("namespace", "ref").Order("namespace").Order(versionOrder).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("storage: load the names of the rows: %w", err)
	}
	names := make([]domain.Namespace, len(rows))
	for i, row := range rows {
		names[i] = rowName(row)
	}
	return names, nil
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

func loadRepository(
	db *gormdb.DB,
	repository string,
) ([]domain.Arrow, error) {
	var rows []arrowVersionRow
	err := db.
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

func unmarshalArrow(
	data []byte,
) (*domain.Arrow, error) {
	var arrow domain.Arrow
	if err := json.Unmarshal(data, &arrow); err != nil {
		return nil, fmt.Errorf("storage: unmarshal manifest: %w", err)
	}
	return &arrow, nil
}

func assemble(
	parents []arrowRow,
	versions map[string][]VersionRef,
) []ViewModel {
	result := make([]ViewModel, 0, len(parents))
	for _, parent := range parents {
		result = append(result, viewModelOf(parent, versions[parent.Namespace]))
	}
	return result
}

func viewModelOf(
	parent arrowRow,
	versions []VersionRef,
) ViewModel {
	vm := ViewModel{
		Namespace:  domain.Namespace(parent.Namespace),
		Versions:   versions,
		Provenance: parent.Provenance,
	}
	if len(versions) == 0 {
		vm.Versions = []VersionRef{}
		return vm
	}
	vm.Metadata = versions[0].Metadata
	return vm
}
