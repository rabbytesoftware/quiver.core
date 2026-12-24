package storage

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func refreshParent(
	tx *gormdb.DB,
	bare string,
) error {
	var rows []arrowVersionRow
	if err := tx.Where("namespace = ?", bare).
		Order(versionOrder).
		Find(&rows).Error; err != nil {
		return fmt.Errorf("storage: load versions: %w", err)
	}

	preferred, err := preferredOf(rows)
	if err != nil {
		return err
	}
	if err := writeParent(tx, bare, preferred, latestInstalledAt(rows)); err != nil {
		return err
	}
	if err := replaceTags(tx, bare, preferred.Tags); err != nil {
		return err
	}
	return replaceFTS(tx, bare, preferred)
}

func preferredOf(
	rows []arrowVersionRow,
) (domain.Arrow, error) {
	if len(rows) == 0 {
		return domain.Arrow{}, nil
	}
	arrow, err := unmarshalArrow(rows[0].Manifest)
	if err != nil {
		return domain.Arrow{}, err
	}
	return *arrow, nil
}

func latestInstalledAt(
	rows []arrowVersionRow,
) int64 {
	if len(rows) == 0 {
		return 0
	}
	latest := slices.MaxFunc(rows, func(a, b arrowVersionRow) int {
		return cmp.Compare(a.InstalledAt, b.InstalledAt)
	})
	return latest.InstalledAt
}

func writeParent(
	tx *gormdb.DB,
	bare string,
	preferred domain.Arrow,
	updatedAt int64,
) error {
	parent := arrowRow{
		Namespace:     bare,
		ArrowMeta:     preferred.ArrowMeta,
		Provenance:    provenanceOf(preferred),
		UserInstalled: preferred.UserInstalled,
		UpdatedAt:     updatedAt,
	}
	if preferred.Extends != nil {
		parent.Extends = preferred.Extends.Arrow.String()
		parent.ExtensionType = preferred.Extends.Type
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "namespace"}},
		UpdateAll: true,
	}).Create(&parent).Error; err != nil {
		return fmt.Errorf("storage: upsert arrow: %w", err)
	}
	return nil
}

func provenanceOf(
	arrow domain.Arrow,
) string {
	if arrow.UserInstalled {
		return ProvenanceInstalled
	}
	return ProvenanceDependency
}

func replaceTags(
	tx *gormdb.DB,
	bare string,
	tags []string,
) error {
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowTagRow{}).Error; err != nil {
		return fmt.Errorf("storage: clear tags: %w", err)
	}
	for _, tag := range dedupe(tags) {
		if err := tx.Create(&arrowTagRow{Namespace: bare, Tag: tag}).Error; err != nil {
			return fmt.Errorf("storage: write tag: %w", err)
		}
	}
	return nil
}

func dedupe(
	values []string,
) []string {
	seen := make(map[string]bool, len(values))
	return slices.DeleteFunc(slices.Clone(values), func(v string) bool {
		repeated := seen[v]
		seen[v] = true
		return repeated
	})
}

func replaceFTS(
	tx *gormdb.DB,
	bare string,
	arrow domain.Arrow,
) error {
	if err := tx.Exec(
		`DELETE FROM catalog_arrows_fts WHERE namespace = ?`, bare,
	).Error; err != nil {
		return fmt.Errorf("storage: clear fts: %w", err)
	}
	if err := tx.Exec(
		`INSERT INTO catalog_arrows_fts (namespace, name, description, tags)
		 VALUES (?, ?, ?, ?)`,
		bare, arrow.Name, arrow.Description, strings.Join(arrow.Tags, " "),
	).Error; err != nil {
		return fmt.Errorf("storage: write fts: %w", err)
	}
	return nil
}
