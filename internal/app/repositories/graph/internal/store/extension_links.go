package store

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

type ExtensionLinks struct {
	db *gorm.DB
}

func NewExtensionLinks(
	db *gorm.DB,
) (*ExtensionLinks, error) {
	if db == nil {
		return nil, errors.New("graph extension links: db must not be nil")
	}
	if err := db.AutoMigrate(&ExtensionLinkRow{}); err != nil {
		return nil, fmt.Errorf("graph extension links: migrate: %w", err)
	}
	return &ExtensionLinks{db: db}, nil
}

func (l *ExtensionLinks) Save(
	ctx context.Context,
	link ExtensionLinkRow,
) error {
	if err := l.db.WithContext(ctx).Save(&link).Error; err != nil {
		return fmt.Errorf("save extension link: %w", err)
	}
	return nil
}

func (l *ExtensionLinks) Delete(
	ctx context.Context,
	extension string,
) error {
	err := l.db.WithContext(ctx).Where("extension = ?", extension).Delete(&ExtensionLinkRow{}).Error
	if err != nil {
		return fmt.Errorf("delete extension link: %w", err)
	}
	return nil
}

func (l *ExtensionLinks) Rename(
	ctx context.Context,
	from string,
	to string,
) error {
	err := l.db.WithContext(ctx).Transaction(func(
		tx *gorm.DB,
	) error {
		return errors.Join(renameParent(tx, from, to), renameExtension(tx, from, to))
	})
	if err != nil {
		return fmt.Errorf("rename extension links: %w", err)
	}
	return nil
}

func renameParent(
	tx *gorm.DB,
	from string,
	to string,
) error {
	return tx.Model(&ExtensionLinkRow{}).Where("parent = ?", from).Update("parent", to).Error
}

func renameExtension(
	tx *gorm.DB,
	from string,
	to string,
) error {
	var moving int64
	if err := tx.Model(&ExtensionLinkRow{}).Where("extension = ?", from).Count(&moving).Error; err != nil || moving == 0 {
		return err
	}
	if err := tx.Where("extension = ? AND extension <> ?", to, from).Delete(&ExtensionLinkRow{}).Error; err != nil {
		return err
	}
	return tx.Model(&ExtensionLinkRow{}).Where("extension = ?", from).Update("extension", to).Error
}

func (l *ExtensionLinks) To(
	ctx context.Context,
	parent string,
) (links []ExtensionLinkRow, err error) {
	err = l.db.WithContext(ctx).Where("parent = ?", parent).Order("extension").Find(&links).Error
	if err != nil {
		return nil, fmt.Errorf("read links to a parent: %w", err)
	}
	return links, nil
}

func (l *ExtensionLinks) Of(
	ctx context.Context,
	extension string,
) (link ExtensionLinkRow, found bool, err error) {
	result := l.db.WithContext(ctx).Where("extension = ?", extension).Limit(1).Find(&link)
	if result.Error != nil {
		return ExtensionLinkRow{}, false, fmt.Errorf("read an extension's link: %w", result.Error)
	}
	return link, result.RowsAffected > 0, nil
}
