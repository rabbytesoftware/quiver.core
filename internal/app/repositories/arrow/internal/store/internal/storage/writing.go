package storage

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func replaceVersions(
	tx *gormdb.DB,
	bare string,
	versions []VersionRef,
) error {
	if err := clearVersions(tx, bare); err != nil {
		return err
	}
	for _, version := range versions {
		if err := writeVersion(tx, bare, version.Namespace, version.Metadata); err != nil {
			return err
		}
	}
	return refreshParent(tx, bare)
}

func replaceVersion(
	tx *gormdb.DB,
	ns domain.Namespace,
	arrow domain.Arrow,
) error {
	bare := ns.BareNamespace().String()
	if err := writeVersion(tx, bare, ns, arrow); err != nil {
		return err
	}
	return refreshParent(tx, bare)
}

func clearVersions(
	tx *gormdb.DB,
	bare string,
) error {
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowVersionRow{}).Error; err != nil {
		return fmt.Errorf("storage: clear versions: %w", err)
	}
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowOSRow{}).Error; err != nil {
		return fmt.Errorf("storage: clear os: %w", err)
	}
	return nil
}

func writeVersion(
	tx *gormdb.DB,
	bare string,
	ns domain.Namespace,
	arrow domain.Arrow,
) error {
	manifest, err := json.Marshal(arrow)
	if err != nil {
		return fmt.Errorf("storage: marshal manifest: %w", err)
	}

	ref := ns.Ref()
	row := arrowVersionRow{
		Namespace:     bare,
		Ref:           ref,
		InstalledAt:   arrow.InstalledAt.Unix(),
		LastUsedAt:    arrow.LastUsedAt.Unix(),
		UserInstalled: arrow.UserInstalled,
		Manifest:      manifest,
	}
	if arrow.Extends != nil {
		row.Extends = arrow.Extends.Arrow.String()
		row.ExtensionType = arrow.Extends.Type
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "namespace"}, {Name: "ref"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"installed_at", "last_used_at", "user_installed", "manifest", "extends", "extension_type",
		}),
	}).Create(&row).Error; err != nil {
		return fmt.Errorf("storage: upsert version: %w", err)
	}

	return replaceOS(tx, bare, ref, arrow.Targets)
}

func replaceOS(
	tx *gormdb.DB,
	bare string,
	ref string,
	targets map[domain.OS]domain.Target,
) error {
	if err := tx.Where("namespace = ? AND ref = ?", bare, ref).
		Delete(&arrowOSRow{}).Error; err != nil {
		return fmt.Errorf("storage: clear os: %w", err)
	}
	for _, os := range slices.Sorted(maps.Keys(targets)) {
		row := arrowOSRow{Namespace: bare, Ref: ref, OS: string(os)}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("storage: write os: %w", err)
		}
	}
	return nil
}
