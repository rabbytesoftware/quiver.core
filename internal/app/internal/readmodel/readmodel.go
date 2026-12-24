package readmodel

import (
	"log/slog"

	gormdb "gorm.io/gorm"

	adapterSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
)

func Close(
	db *gormdb.DB,
) error {
	if db == nil {
		return nil
	}
	return adapterSqlite.CloseDB(db)
}

func Discard(
	db *gormdb.DB,
) {
	if db == nil {
		return
	}
	if err := adapterSqlite.CloseDB(db); err != nil {
		slog.Warn("app container: close db after failed construction", "err", err)
	}
}
