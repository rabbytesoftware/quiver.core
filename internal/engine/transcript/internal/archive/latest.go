package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/note"
)

const latestFile = "latest.json"

type latest struct {
	Run string `json:"run"`
}

func nameLatest(
	folder string,
	run string,
) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return fmt.Errorf("archive: folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	return note.Write(root, latestFile, latest{Run: run})
}

func loadLatest(
	folder string,
	half int64,
) (*held, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("archive: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	named, err := note.Read[latest](root, latestFile)
	if err != nil {
		return nil, fmt.Errorf("archive: latest run: %w", err)
	}
	return load(folder, named.Run, half)
}

func unnameLatest(
	folder string,
) error {
	err := os.Remove(filepath.Join(folder, latestFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("archive: forget: %w", err)
	}
	return nil
}

func (a *archive) nameAll() (err error) {
	for slot, run := range a.latest {
		err = errors.Join(err, a.name(slot, run))
	}
	return err
}

func (a *archive) name(
	slot Slot,
	run *held,
) error {
	if !run.isUnnamed {
		return nil
	}
	if err := nameLatest(a.pathOf(slot), run.ID); err != nil {
		return fmt.Errorf("archive: name run %s: %w", run.ID, err)
	}
	run.isUnnamed = false
	return nil
}
