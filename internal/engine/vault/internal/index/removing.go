package index

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (i *Index) EvictExpired(
	now time.Time,
) error {
	return i.db.Transaction(func(tx *gorm.DB) error { return evictFrom(tx, now) })
}

func evictFrom(
	tx *gorm.DB,
	now time.Time,
) error {
	expired := []arrowIndexRow{}
	if err := tx.Where("row_expire_at <= ?", now.Unix()).Find(&expired).Error; err != nil {
		return fmt.Errorf("vault index: select expired: %w", err)
	}
	for _, row := range expired {
		if err := deleteKey(tx, row.Namespace, row.Ref); err != nil {
			return err
		}
	}
	return nil
}

func (i *Index) Forget(
	ns domain.Namespace,
) error {
	bare := ns.BareNamespace().String()

	return i.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("namespace = ?", bare).Delete(&arrowIndexRow{}).Error; err != nil {
			return fmt.Errorf("vault index: forget row: %w", err)
		}
		if err := tx.Where("namespace = ?", bare).Delete(&arrowTagRow{}).Error; err != nil {
			return fmt.Errorf("vault index: forget tags: %w", err)
		}
		if err := tx.Where("namespace = ?", bare).Delete(&arrowOSRow{}).Error; err != nil {
			return fmt.Errorf("vault index: forget os: %w", err)
		}
		if err := tx.Exec(
			`DELETE FROM vault_arrows_fts WHERE namespace = ?`, bare,
		).Error; err != nil {
			return fmt.Errorf("vault index: forget fts: %w", err)
		}
		return nil
	})
}

func deleteKey(
	tx *gorm.DB,
	bare string,
	ref string,
) error {
	if err := tx.Where("namespace = ? AND ref = ?", bare, ref).
		Delete(&arrowIndexRow{}).Error; err != nil {
		return fmt.Errorf("vault index: delete row: %w", err)
	}
	if err := tx.Where("namespace = ? AND ref = ?", bare, ref).
		Delete(&arrowTagRow{}).Error; err != nil {
		return fmt.Errorf("vault index: delete tags: %w", err)
	}
	if err := tx.Where("namespace = ? AND ref = ?", bare, ref).
		Delete(&arrowOSRow{}).Error; err != nil {
		return fmt.Errorf("vault index: delete os: %w", err)
	}
	if err := tx.Exec(
		`DELETE FROM vault_arrows_fts WHERE namespace = ? AND ref = ?`, bare, ref,
	).Error; err != nil {
		return fmt.Errorf("vault index: delete fts: %w", err)
	}
	return nil
}
