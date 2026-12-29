package device

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	gormdb "gorm.io/gorm"

	adapterSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
)

const legacyFile = "device_store.db"

func OpenLegacy(
	storePath string,
) (*gormdb.DB, error) {
	path := filepath.Join(storePath, legacyFile)
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat device db: %w", err)
	}
	db, err := adapterSqlite.OpenDB(path)
	if err != nil {
		return nil, fmt.Errorf("open device db: %w", err)
	}
	return db, nil
}

func RetireLegacy(
	db *gormdb.DB,
	storePath string,
) *gormdb.DB {
	if db == nil {
		return nil
	}
	err := adapterSqlite.CloseDB(db)
	if err != nil {
		slog.WarnContext(context.Background(), "device: close legacy db", "err", err)
		return nil
	}
	adapterSqlite.SetAsideLegacyFile(filepath.Join(storePath, legacyFile))
	return nil
}
