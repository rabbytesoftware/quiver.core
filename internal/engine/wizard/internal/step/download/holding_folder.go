package download

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
)

const (
	ownerFile   = "owner"
	ownerMode   = 0o600
	holdingMode = 0o750
)

var heldName = regexp.MustCompile(`^([0-9a-f]{64})(\..+)?$`)

func ClaimHolding(
	folder string,
	owner string,
) error {
	if err := os.MkdirAll(folder, holdingMode); err != nil {
		return fmt.Errorf("claim the holding folder: %w", err)
	}
	if ownerOf(folder) == owner {
		return nil
	}
	if err := os.WriteFile(filepath.Join(folder, ownerFile), []byte(owner), ownerMode); err != nil {
		return fmt.Errorf("claim the holding folder: %w", err)
	}
	return nil
}

func ownerOf(
	folder string,
) string {
	owner, err := os.ReadFile(filepath.Join(filepath.Clean(folder), ownerFile))
	if err != nil {
		return ""
	}
	return string(owner)
}

func ClearHolding(
	folder string,
) error {
	info, err := os.Lstat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("clear the holding folder: %w", err)
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return fmt.Errorf("clear the holding folder: %w", err)
	}
	return clearEntries(folder, entries)
}

func clearEntries(
	folder string,
	entries []fs.DirEntry,
) error {
	isForeign := func(entry fs.DirEntry) bool { return entry.Name() != ownerFile && !heldName.MatchString(entry.Name()) }
	failures := []error{}
	for _, entry := range entries {
		name := heldName.FindStringSubmatch(entry.Name())
		if name == nil {
			continue
		}
		failures = append(failures, clearHeld(filepath.Join(folder, name[1])))
	}
	if slices.ContainsFunc(entries, isForeign) {
		return errors.Join(failures...)
	}
	return errors.Join(append(failures, removed(filepath.Join(folder, ownerFile)), removed(folder))...)
}

func clearHeld(
	path string,
) error {
	return errors.Join(removed(path), removed(path+sealSuffix), fns.DiscardPartial(path+partialSuffix))
}
