package workfs

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const (
	AsideSuffix = ".quiver-old"
	asideMarker = AsideSuffix + "-"
)

func Inside(
	dir string,
	path string,
) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && RelInside(rel)
}

func RelInside(
	rel string,
) bool {
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func Relocate(
	path string,
	from string,
	to string,
) string {
	rel, err := filepath.Rel(from, path)
	if path == "" || err != nil || !RelInside(rel) {
		return path
	}
	return filepath.Join(to, rel)
}

// Swap moves staged into dest. A previous dest is only renamed to aside, never
// deleted, so a failed move into place can put it back; the caller removes
// aside once the swap succeeded.
func Swap(
	staged string,
	dest string,
	aside string,
	rename func(string, string) error,
) error {
	err := rename(dest, aside)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("move %s aside, a program may be using it: %w", dest, err)
	}
	previous := err == nil

	if err := rename(staged, dest); err != nil {
		moveErr := fmt.Errorf("move %s into place: %w", dest, err)
		if previous {
			return errors.Join(moveErr, rename(aside, dest))
		}
		return moveErr
	}
	return nil
}

func AsideOf(
	path string,
) string {
	dir, base := filepath.Split(path)
	return filepath.Join(dir, "."+base+asideMarker+rand.Text())
}

func Vacate(
	path string,
	remove func(path string) error,
	rename func(from, to string) error,
) error {
	err := remove(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	isFilledFolder := errors.Is(err, fs.ErrExist)
	if isFilledFolder {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	if asideErr := rename(path, AsideOf(path)); asideErr != nil {
		return fmt.Errorf("replace %s, a program may be using it: %w", path, errors.Join(err, asideErr))
	}
	return nil
}

func SweepAsides(
	dir string,
	list func(dir string) ([]fs.DirEntry, error),
	removeAll func(path string) error,
) {
	entries, err := list(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") && strings.Contains(entry.Name(), asideMarker) {
			_ = removeAll(filepath.Join(dir, entry.Name()))
		}
	}
}
