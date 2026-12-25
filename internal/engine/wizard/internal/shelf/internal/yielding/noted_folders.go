package yielding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/fsguard"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

const (
	notesFile = "folders.json"
	fileMode  = 0o600
)

func (y *Yielding) setFoldersAside(
	ctx context.Context,
	workdir string,
	folders []string,
) error {
	if len(folders) == 0 {
		return nil
	}
	all, err := noted(workdir)
	if err != nil {
		return fmt.Errorf("which folders were on the path: %w", err)
	}
	for _, folder := range folders {
		inside, err := filepath.Rel(workdir, folder)
		if err != nil {
			return fmt.Errorf("note %s: %w", folder, err)
		}
		if slices.Contains(all, inside) {
			continue
		}
		all = append(all, inside)
	}
	if err := note(workdir, all); err != nil {
		return err
	}
	return y.takeDown(ctx, folders)
}

func (y *Yielding) takeDown(
	ctx context.Context,
	folders []string,
) error {
	for _, folder := range folders {
		if err := y.folders.TakeDown(ctx, folder); err != nil {
			return fmt.Errorf("take %s off the path: %w", folder, err)
		}
	}
	return nil
}

func note(
	workdir string,
	folders []string,
) error {
	notes, err := json.Marshal(folders)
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
	l models.Layout,
	workdir string,
	from []models.Claim,
) error {
	folders, err := noted(workdir)
	if err != nil {
		return fmt.Errorf("which folders were on the path: %w", err)
	}
	if len(folders) == 0 {
		return nil
	}
	for _, folder := range folders {
		if !filepath.IsLocal(folder) {
			continue
		}
		if err := y.putFolderBack(ctx, l, filepath.Join(workdir, folder), from); err != nil {
			return err
		}
	}
	return os.Remove(filepath.Join(workdir, aside, notesFile))
}

func (y *Yielding) putFolderBack(
	ctx context.Context,
	l models.Layout,
	folder string,
	from []models.Claim,
) error {
	commands, err := commandsIn(folder)
	if err != nil {
		return err
	}
	for _, taker := range from {
		if err := y.takeOver(ctx, l, commands, taker); err != nil {
			return err
		}
	}
	return y.folders.PutBack(ctx, folder)
}

func (y *Yielding) takeOver(
	ctx context.Context,
	l models.Layout,
	commands []string,
	taker models.Claim,
) error {
	folders, err := y.folders.ClaimedFolders(l, taker)
	if err != nil {
		return err
	}
	taken := []string{}
	for _, folder := range folders {
		theirs, err := commandsIn(folder)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(theirs, func(command string) bool { return slices.Contains(commands, command) }) {
			continue
		}
		taken = append(taken, folder)
	}
	return y.setFoldersAside(ctx, taker.Workdir, taken)
}

func commandsIn(
	folder string,
) (commands []string, err error) {
	names, err := namesIn(folder)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if !fsguard.HasSuffixFold(name, models.ExeExt) {
			continue
		}
		commands = append(commands, strings.ToLower(name))
	}
	return commands, nil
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
