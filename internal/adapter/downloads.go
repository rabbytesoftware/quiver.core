package adapter

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

const (
	downloadsFile          = "downloads.db"
	downloadsSnapshotsFile = "downloads_snapshots.db"
	damagedSuffix          = ".damaged"
)

func (c *Container) RenewDownload(
	cause error,
) error {
	shutdown.CloseAll(c.downloadClosers...)
	if err := setAside(c.eventsPath, cause, downloadsFile, downloadsSnapshotsFile); err != nil {
		return err
	}
	stores, closers, err := openStores(c.eventsPath, "download", downloadsFile, downloadsSnapshotsFile)
	if err != nil {
		return err
	}
	c.Download, c.downloadClosers = stores, closers
	return nil
}

func setDamagedDownloadsAside(
	folder string,
) error {
	if err := sqlite.Verify(filepath.Join(folder, downloadsFile)); errors.Is(err, sqlite.ErrDamaged) {
		return setAside(folder, err, downloadsFile, downloadsSnapshotsFile)
	}
	if err := sqlite.Verify(filepath.Join(folder, downloadsSnapshotsFile)); errors.Is(err, sqlite.ErrDamaged) {
		return setAside(folder, err, downloadsSnapshotsFile)
	}
	return nil
}

func setAside(
	folder string,
	cause error,
	files ...string,
) error {
	slog.Error("adapter: the stored downloads can't be read; they are set aside",
		"folder", folder, "files", files, "suffix", damagedSuffix, "err", cause)
	for _, file := range files {
		if err := setFileAside(filepath.Join(folder, file)); err != nil {
			return fmt.Errorf("adapter: set the stored downloads aside: %w", err)
		}
	}
	return nil
}

func setFileAside(
	path string,
) error {
	for _, journal := range []string{"", "-journal", "-wal", "-shm"} {
		err := os.Rename(path+journal, path+damagedSuffix+journal)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
