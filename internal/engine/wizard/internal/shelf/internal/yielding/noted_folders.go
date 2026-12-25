package yielding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	notesFile = "folders.json"
	fileMode  = 0o600
)

func note(
	workdir string,
	folders []string,
) error {
	if len(folders) == 0 {
		return nil
	}
	inside := make([]string, len(folders))
	for i, folder := range folders {
		rel, err := filepath.Rel(workdir, folder)
		if err != nil {
			return fmt.Errorf("note %s: %w", folder, err)
		}
		inside[i] = rel
	}
	notes, err := json.Marshal(inside)
	if err != nil {
		return fmt.Errorf("note the folders on the path: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(workdir, aside), folderMode); err != nil {
		return fmt.Errorf("note the folders on the path: %w", err)
	}
	return os.WriteFile(filepath.Join(workdir, aside, notesFile), notes, fileMode)
}

func (y *Yielding) putBack(
	ctx context.Context,
	workdir string,
) error {
	folders, err := noted(workdir)
	if err != nil {
		return fmt.Errorf("which folders were on the path: %w", err)
	}
	for _, folder := range folders {
		if !filepath.IsLocal(folder) {
			continue
		}
		if err := y.folders.PutBack(ctx, filepath.Join(workdir, folder)); err != nil {
			return err
		}
	}
	return nil
}

func noted(
	workdir string,
) (folders []string, err error) {
	root, err := os.OpenRoot(workdir)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	notes, err := root.ReadFile(filepath.Join(aside, notesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return folders, json.Unmarshal(notes, &folders)
}
