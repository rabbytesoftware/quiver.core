package storage

import (
	"fmt"

	gormdb "gorm.io/gorm"
)

func deleteNamespace(
	tx *gormdb.DB,
	bare string,
) error {
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowRow{}).Error; err != nil {
		return fmt.Errorf("storage: delete arrow: %w", err)
	}
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowVersionRow{}).Error; err != nil {
		return fmt.Errorf("storage: delete versions: %w", err)
	}
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowTagRow{}).Error; err != nil {
		return fmt.Errorf("storage: delete tags: %w", err)
	}
	if err := tx.Where("namespace = ?", bare).
		Delete(&arrowOSRow{}).Error; err != nil {
		return fmt.Errorf("storage: delete os: %w", err)
	}
	if err := tx.Exec(
		`DELETE FROM catalog_arrows_fts WHERE namespace = ?`, bare,
	).Error; err != nil {
		return fmt.Errorf("storage: delete fts: %w", err)
	}
	return nil
}
