package legacydevice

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

const fileName = "device_store.db"

func Open(
	storePath string,
) (*gormdb.DB, error) {
	path := filepath.Join(storePath, fileName)
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app container: stat device db: %w", err)
	}
	db, err := adapterSqlite.OpenDB(path)
	if err != nil {
		return nil, fmt.Errorf("app container: open device db: %w", err)
	}
	return db, nil
}

func Retire(
	db *gormdb.DB,
	storePath string,
) *gormdb.DB {
	if db == nil {
		return nil
	}
	err := adapterSqlite.CloseDB(db)
	if err != nil {
		slog.WarnContext(context.Background(), "app container: close legacy device db", "err", err)
		return nil
	}
	adapterSqlite.SetAsideLegacyFile(filepath.Join(storePath, fileName))
	return nil
}
