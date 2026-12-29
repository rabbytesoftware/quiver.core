package store

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type DepEdgeRow struct {
	FromNamespace string `gorm:"primaryKey;column:from_namespace;index:idx_graph_dep_edges_from"`
	FromVersion   string `gorm:"primaryKey;column:from_version;index:idx_graph_dep_edges_from"`
	ToNamespace   string `gorm:"primaryKey;column:to_namespace;index:idx_graph_dep_edges_to"`
	ToVersion     string `gorm:"not null;column:to_version;index:idx_graph_dep_edges_to"`
	Constraint    string `gorm:"not null;column:constraint"`
	DepType       string `gorm:"not null;column:dep_type"`
}

func (DepEdgeRow) TableName() string { return "graph_dep_edges" }

type DepEdgeStore interface {
	Save(
		ctx context.Context,
		fromNs, fromVersion string,
		rows []DepEdgeRow,
	) error

	DeleteFrom(
		ctx context.Context,
		fromNs, fromVersion string,
	) error

	// DeleteTo removes the edges pointing at one namespace@ref. The ref is part
	// of the key because a row names the ref it depends on, and two refs of the
	// same namespace are two different dependencies.
	DeleteTo(
		ctx context.Context,
		toNs, toVersion string,
	) error

	ByDependency(
		ctx context.Context,
		toNs, toVersion string,
	) ([]DepEdgeRow, error)

	EdgesTo(
		ctx context.Context,
		toNs string,
		toVersion string,
	) ([]DepEdgeRow, error)

	HasAnyDependents(
		ctx context.Context,
		toNs string,
		toVersion string,
		excludeFromNs string,
	) (bool, error)

	Placements
}

type Placements interface {
	PlaceExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	ReleaseExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, isPlaced bool, err error)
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

	if err := db.AutoMigrate(&DepEdgeRow{}); err != nil {
		return nil, fmt.Errorf("graph dep edge store: migrate: %w", err)
	}

	return &depEdgeStore{db: db}, nil
}

func (s *depEdgeStore) Save(
	ctx context.Context,
	fromNs, fromVersion string,
	rows []DepEdgeRow,
) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("from_namespace = ? AND from_version = ? AND dep_type <> ?", fromNs, fromVersion, domain.ExtendsDep).
			Delete(&DepEdgeRow{}).Error; err != nil {
			return err
		}

		if len(rows) == 0 {
			return nil
		}

		return tx.Create(&rows).Error
	})
}

func (s *depEdgeStore) DeleteFrom(
	ctx context.Context,
	fromNs, fromVersion string,
) error {
	return s.db.WithContext(ctx).
		Where("from_namespace = ? AND from_version = ?", fromNs, fromVersion).
		Delete(&DepEdgeRow{}).Error
}

func (s *depEdgeStore) DeleteTo(
	ctx context.Context,
	toNs, toVersion string,
) error {
	return s.db.WithContext(ctx).
		Where("to_namespace = ? AND to_version = ?", toNs, toVersion).
		Delete(&DepEdgeRow{}).Error
}

func (s *depEdgeStore) ByDependency(
	ctx context.Context,
	toNs, toVersion string,
) ([]DepEdgeRow, error) {
	var rows []DepEdgeRow
	err := s.db.WithContext(ctx).
		Where("to_namespace = ? AND to_version = ?", toNs, toVersion).
		Find(&rows).Error
	return rows, err
}

func (s *depEdgeStore) EdgesTo(
	ctx context.Context,
	toNs string,
	toVersion string,
) ([]DepEdgeRow, error) {
	var rows []DepEdgeRow
	err := s.db.WithContext(ctx).
		Where("to_namespace = ?", toNs).
		Where("dep_type <> ? OR to_version = ?", domain.ExtendsDep, toVersion).
		Find(&rows).Error
	return rows, err
}

func (s *depEdgeStore) HasAnyDependents(
	ctx context.Context,
	toNs string,
	toVersion string,
	excludeFromNs string,
) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&DepEdgeRow{}).
		Where("to_namespace = ? AND from_namespace != ?", toNs, excludeFromNs).
		Where("dep_type <> ? OR to_version = ?", domain.ExtendsDep, toVersion).
		Limit(1).
		Count(&count).Error
	return count > 0, err
}

func (s *depEdgeStore) PlaceExtension(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	return s.db.WithContext(ctx).
		Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&DepEdgeRow{
			FromNamespace: extension.BareNamespace().String(),
			FromVersion:   extension.Ref(),
			ToNamespace:   parent.BareNamespace().String(),
			ToVersion:     parent.Ref(),
			DepType:       string(domain.ExtendsDep),
		}).Error
}

func (s *depEdgeStore) ReleaseExtension(
	ctx context.Context,
	extension domain.Namespace,
) error {
	return s.db.WithContext(ctx).
		Where(placedFrom(extension)).
		Delete(&DepEdgeRow{}).Error
}

func (s *depEdgeStore) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error) {
	var rows []DepEdgeRow
	err = s.db.WithContext(ctx).Where(placedFrom(extension)).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	return domain.Namespace(rows[0].ToNamespace).WithRef(rows[0].ToVersion), true, nil
}

func placedFrom(
	extension domain.Namespace,
) *DepEdgeRow {
	return &DepEdgeRow{
		FromNamespace: extension.BareNamespace().String(),
		FromVersion:   extension.Ref(),
		DepType:       string(domain.ExtendsDep),
	}
}
