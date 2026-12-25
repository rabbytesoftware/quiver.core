package sqlite

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func importLegacyDB[Row any](
	host *gorm.DB,
	legacy *gorm.DB,
) (int, error) {
	var model Row
	if legacy == nil || !legacy.Migrator().HasTable(&model) {
		return 0, nil
	}
	var rows []Row
	err := legacy.Find(&rows).Error
	if err != nil {
		return 0, fmt.Errorf("read legacy rows: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	err = host.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	if err != nil {
		return 0, fmt.Errorf("copy %d rows: %w", len(rows), err)
	}
	return len(rows), nil
}

func ImportLegacyFile[Row any](
	host *gorm.DB,
	legacyPath string,
) (int, error) {
	if legacyPath == "" {
		return 0, nil
	}
	_, err := os.Stat(legacyPath)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("stat %s: %w", legacyPath, err)
	}

	legacy, err := OpenDB(legacyPath)
	if err != nil {
		return 0, err
	}
	copied, err := importLegacyDB[Row](host, legacy)
	closeErr := CloseDB(legacy)
	if err != nil {
		return 0, fmt.Errorf("import %s: %w", legacyPath, err)
	}
	if closeErr != nil {
		return 0, closeErr
	}
	setAsideLegacyFile(legacyPath)
	return copied, nil
}

func setAsideLegacyFile(
	legacyPath string,
) {
	err := os.Rename(legacyPath, legacyPath+".migrated")
	if err != nil {
		slog.WarnContext(context.Background(), "legacy read model: keep the file where it is",
			"path", legacyPath, "err", err)
		return
	}
	slog.InfoContext(context.Background(), "legacy read model: moved into the events database",
		"legacy", legacyPath+".migrated")
}
