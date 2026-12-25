package archive

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/filename"
)

func keepOnly(
	folder string,
	kept []*held,
) error {
	if len(kept) == 0 {
		err := os.RemoveAll(folder)
		tidy(folder)
		return err
	}
	names := make([]string, 0, len(kept))
	for _, run := range kept {
		names = append(names, filename.Filename(run.ID))
	}
	entries, err := os.ReadDir(folder)
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if entry.Name() == latestFile || slices.Contains(names, name) {
			continue
		}
		err = errors.Join(err, os.Remove(filepath.Join(folder, entry.Name())))
	}
	return err
}

func foldersIn(
	folder string,
) (names []string) {
	entries, err := fns.Entries(folder)
	if !errors.Is(err, fs.ErrNotExist) {
		warn(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		names = append(names, entry.Name())
	}
	return names
}

func warn(
	err error,
) {
	if err != nil {
		slog.Warn("archive: output that was left could not be put in order", "err", err)
	}
}

func tidy(
	folder string,
) {
	if err := os.Remove(folder); err == nil || errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(filepath.Dir(folder))
	}
}
