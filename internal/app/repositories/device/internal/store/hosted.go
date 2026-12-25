package store

import (
	"context"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/domain/auth"
)

type hostedStore struct {
	*gormStore
}

func NewHosted(
	host *gormdb.DB,
	legacyPath string,
) (TxStore, error) {
	if host == nil {
		return nil, fmt.Errorf("device store: host db is required")
	}
	if err := host.AutoMigrate(&deviceRow{}); err != nil {
		return nil, fmt.Errorf("device store: migrate: %w", err)
	}
	if _, err := sqlite.ImportLegacyFile[deviceRow](host, legacyPath); err != nil {
		return nil, fmt.Errorf("device store: import legacy rows: %w", err)
	}
	return &hostedStore{gormStore: &gormStore{db: host}}, nil
}

func (s *hostedStore) Close() error {
	return nil
}

func (s *hostedStore) UpsertTx(
	ctx context.Context,
	tx asynxModels.Tx,
	d auth.Device,
) error {
	session, err := eventstore.TxSession(ctx, s.db, tx)
	if err != nil {
		return fmt.Errorf("device store: upsert: %w", err)
	}
	row := toRow(d)
	err = session.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		UpdateAll: true,
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("device store: upsert: %w", err)
	}
	return nil
}
