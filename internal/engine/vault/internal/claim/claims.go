package claim

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

type Claims []string

func OnDisk(
	paths []string,
) Claims {
	return slices.DeleteFunc(slices.Clone(Claims(paths)), isMissing)
}

func isMissing(
	path string,
) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func (c Claims) Includes(
	path string,
) bool {
	return slices.ContainsFunc(c, func(claimed string) bool { return SamePlace(claimed, path) })
}

func (c Claims) Covers(
	path string,
) bool {
	return slices.ContainsFunc(c, func(claimed string) bool { return isInside(path, claimed) })
}

func (c Claims) Inside(
	dir string,
) Claims {
	return slices.DeleteFunc(slices.Clone(c), func(claimed string) bool { return !isInside(claimed, dir) })
}

func isInside(
	path string,
	dir string,
) bool {
	parent := filepath.Dir(path)
	if parent == path {
		return false
	}
	return SamePlace(parent, dir) || isInside(parent, dir)
}

func (c Claims) RemoveOthers(
	dir string,
) error {
	inside := c.Inside(dir)
	if len(inside) == 0 {
		return os.RemoveAll(dir)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(dir)
	failures := []error{err}
	for _, entry := range entries {
		failures = append(failures, inside.removeUnlessTaken(filepath.Join(dir, entry.Name())))
	}
	return errors.Join(failures...)
}

func (c Claims) removeUnlessTaken(
	path string,
) error {
	if c.Includes(path) {
		return nil
	}
	return c.RemoveOthers(path)
}
