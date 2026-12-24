package adapter

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
)

const (
	downloadsFile          = "downloads.db"
	downloadsSnapshotsFile = "downloads_snapshots.db"
	damagedMark            = ".damaged-"
	damagedAt              = "20060102T150405.000000000"
)

func setDamagedDownloadsAside(
	folder string,
) error {
	facts := []string{downloadsFile, downloadsSnapshotsFile}
	if err := setAsideIfDamaged(folder, downloadsFile, facts); err != nil {
		return err
	}
	return setAsideIfDamaged(folder, downloadsSnapshotsFile, facts[1:])
}

func setAsideIfDamaged(
	folder string,
	file string,
	files []string,
) error {
	err := sqlite.Verify(filepath.Join(folder, file))
	if err == nil {
		return nil
	}
	if !errors.Is(err, sqlite.ErrDamaged) {
		return fmt.Errorf("adapter: check the stored downloads: %w", err)
	}
	return setAside(folder, files, err)
}

func setAside(
	folder string,
	files []string,
	cause error,
) error {
	suffix := damagedMark + time.Now().UTC().Format(damagedAt)
	slog.Error("adapter: the stored downloads can't be read; they are set aside",
		"folder", folder, "files", files, "suffix", suffix, "err", cause)
	for _, file := range files {
		if err := setFileAside(filepath.Join(folder, file), suffix); err != nil {
			return fmt.Errorf("adapter: set the stored downloads aside: %w", err)
		}
	}
	return nil
}

func setFileAside(
	path string,
	suffix string,
) error {
	for _, journal := range []string{"", "-journal", "-wal", "-shm"} {
		err := os.Rename(path+journal, path+suffix+journal)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
