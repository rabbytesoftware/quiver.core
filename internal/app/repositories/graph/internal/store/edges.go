package store

import (
	"context"
	"fmt"
	"slices"

	"gorm.io/gorm"
)

type DepEdgeStore interface {
	Save(
		ctx context.Context,
		fromNs string,
		fromVersion string,
		rows []DepEdgeRow,
	) error

	DeleteFrom(
		ctx context.Context,
		fromNs string,
		fromVersion string,
	) error

	DeleteTo(
		ctx context.Context,
		toNs string,
		toVersion string,
	) error

	ByDependency(
		ctx context.Context,
		toNs string,
		toVersion string,
	) ([]DepEdgeRow, error)

	EdgesToBare(
		ctx context.Context,
		toNs string,
	) ([]DepEdgeRow, error)
}

type depEdgeStore struct {
	db *gorm.DB
}

func NewDepEdgeStore(
	db *gorm.DB,
) (DepEdgeStore, error) {
	if db == nil {
		return nil, fmt.Errorf("graph dep edge store: db must not be nil")
	}

	if err := keyByVersion(db); err != nil {
		return nil, fmt.Errorf("graph dep edge store: key by version: %w", err)
	}

	if err := db.AutoMigrate(&DepEdgeRow{}); err != nil {
		return nil, fmt.Errorf("graph dep edge store: migrate: %w", err)
	}

	return &depEdgeStore{db: db}, nil
}

func (s *depEdgeStore) Save(
	ctx context.Context,
	fromNs string,
	fromVersion string,
	rows []DepEdgeRow,
) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		own := tx.Where("from_namespace = ? AND from_version = ?", fromNs, fromVersion)
		saved := []DepEdgeRow{}
		if err := own.Session(&gorm.Session{}).Find(&saved).Error; err != nil {
			return err
		}
		if holdTheSame(saved, rows) {
			return nil
		}
		if err := own.Session(&gorm.Session{}).Delete(&DepEdgeRow{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

func holdTheSame(
	saved []DepEdgeRow,
	rows []DepEdgeRow,
) bool {
	return len(saved) == len(rows) && !slices.ContainsFunc(rows, func(row DepEdgeRow) bool {
		return !slices.Contains(saved, row)
	})
}

func (s *depEdgeStore) DeleteFrom(
	ctx context.Context,
	fromNs string,
	fromVersion string,
) error {
	return s.db.WithContext(ctx).
		Where("from_namespace = ? AND from_version = ?", fromNs, fromVersion).
		Delete(&DepEdgeRow{}).Error
}

func (s *depEdgeStore) DeleteTo(
	ctx context.Context,
	toNs string,
	toVersion string,
) error {
	return s.db.WithContext(ctx).
		Where("to_namespace = ? AND to_version = ?", toNs, toVersion).
		Delete(&DepEdgeRow{}).Error
}

func (s *depEdgeStore) ByDependency(
	ctx context.Context,
	toNs string,
	toVersion string,
) ([]DepEdgeRow, error) {
	var rows []DepEdgeRow
	err := s.db.WithContext(ctx).
		Where("to_namespace = ? AND to_version = ?", toNs, toVersion).
		Find(&rows).Error
	return rows, err
}

func (s *depEdgeStore) EdgesToBare(
	ctx context.Context,
	toNs string,
) ([]DepEdgeRow, error) {
	var rows []DepEdgeRow
	err := s.db.WithContext(ctx).
		Where("to_namespace = ?", toNs).
		Find(&rows).Error
	return rows, err
}
