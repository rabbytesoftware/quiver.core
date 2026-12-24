package archive

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/filename"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func (a *archive) sweep() {
	for _, owner := range foldersIn(a.folder) {
		a.sweepOwner(owner)
	}
}

func (a *archive) sweepOwner(
	owner string,
) {
	for _, method := range foldersIn(filepath.Join(a.folder, owner)) {
		a.sweepSlot(Slot{owner: owner, method: method})
	}
}

func (a *archive) sweepSlot(
	slot Slot,
) {
	folder := a.pathOf(slot)
	run, err := loadLatest(folder, a.half)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, recording.ErrNoFile) {
		warn(os.RemoveAll(folder))
		tidy(folder)
		return
	}
	if err != nil {
		warn(errors.Join(err, unnameLatest(folder)))
		return
	}
	run.Finish()
	a.latest[slot] = run
	warn(keepOnly(folder, run.ID))
}

func keepOnly(
	folder string,
	run string,
) error {
	entries, err := os.ReadDir(folder)
	name := filename.Filename(run)
	for _, entry := range entries {
		isKept := entry.Name() == latestFile || strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())) == name
		if isKept {
			continue
		}
		err = errors.Join(err, os.Remove(filepath.Join(folder, entry.Name())))
	}
	return err
}

func foldersIn(
	folder string,
) (names []string) {
	entries, err := os.ReadDir(folder)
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
