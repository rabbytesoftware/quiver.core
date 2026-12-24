package store

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

type ExtensionLinks interface {
	Save(
		ctx context.Context,
		link ExtensionLinkRow,
	) error
	Delete(
		ctx context.Context,
		extension string,
	) error
	To(
		ctx context.Context,
		parent string,
	) ([]ExtensionLinkRow, error)
	Of(
		ctx context.Context,
		extension string,
	) (link ExtensionLinkRow, found bool, err error)
}

type extensionLinks struct {
	db *gorm.DB
}

func NewExtensionLinks(
	db *gorm.DB,
) (ExtensionLinks, error) {
	if db == nil {
		return nil, errors.New("graph extension links: db must not be nil")
	}
	if err := db.AutoMigrate(&ExtensionLinkRow{}); err != nil {
		return nil, fmt.Errorf("graph extension links: migrate: %w", err)
	}
	return &extensionLinks{db: db}, nil
}

func (l *extensionLinks) Save(
	ctx context.Context,
	link ExtensionLinkRow,
) error {
	if err := l.db.WithContext(ctx).Save(&link).Error; err != nil {
		return fmt.Errorf("save extension link: %w", err)
	}
	return nil
}

func (l *extensionLinks) Delete(
	ctx context.Context,
	extension string,
) error {
	err := l.db.WithContext(ctx).Where("extension = ?", extension).Delete(&ExtensionLinkRow{}).Error
	if err != nil {
		return fmt.Errorf("delete extension link: %w", err)
	}
	return nil
}

func (l *extensionLinks) To(
	ctx context.Context,
	parent string,
) (links []ExtensionLinkRow, err error) {
	err = l.db.WithContext(ctx).Where("parent = ?", parent).Order("extension").Find(&links).Error
	if err != nil {
		return nil, fmt.Errorf("read links to a parent: %w", err)
	}
	return links, nil
}

func (l *extensionLinks) Of(
	ctx context.Context,
	extension string,
) (link ExtensionLinkRow, found bool, err error) {
	result := l.db.WithContext(ctx).Where("extension = ?", extension).Limit(1).Find(&link)
	if result.Error != nil {
		return ExtensionLinkRow{}, false, fmt.Errorf("read an extension's link: %w", result.Error)
	}
	return link, result.RowsAffected > 0, nil
}
