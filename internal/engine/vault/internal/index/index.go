package index

import (
	"fmt"

	"gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
)

type Index struct {
	db *gorm.DB
}

func Open(
	dbPath string,
) (*Index, error) {
	db, err := adapterSQLite.OpenDB(dbPath)
	if err != nil {
		return nil, fmt.Errorf("vault index: open: %w", err)
	}

	if err := prepareSchema(db); err != nil {
		_ = adapterSQLite.CloseDB(db)
		return nil, err
	}

	return &Index{db: db}, nil
}

func prepareSchema(
	db *gorm.DB,
) error {
	if err := db.AutoMigrate(
		&arrowIndexRow{},
		&arrowTagRow{},
		&arrowOSRow{},
	); err != nil {
		return fmt.Errorf("vault index: migrate: %w", err)
	}

	if err := db.Exec(
		`CREATE VIRTUAL TABLE IF NOT EXISTS vault_arrows_fts USING fts5(
			namespace UNINDEXED,
			ref UNINDEXED,
			name,
			description,
			tags,
			tokenize = 'trigram'
		)`,
	).Error; err != nil {
		return fmt.Errorf("vault index: create fts: %w", err)
	}

	return nil
}

func (i *Index) Close() error {
	sqlDB, err := i.db.DB()
	if err != nil {
		return fmt.Errorf("vault index: close: %w", err)
	}
	return sqlDB.Close()
}
