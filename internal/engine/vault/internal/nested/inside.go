package nested

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Inside []string

func In(
	folder string,
	recorded []string,
) Inside {
	inside := Inside(recorded)
	for _, name := range strings.Split(folder, "/") {
		inside = inside.below(name)
	}
	return inside
}

func (i Inside) below(
	name string,
) Inside {
	below := Inside{}
	for _, folder := range i {
		first, rest, isDeeper := strings.Cut(folder, "/")
		if !isDeeper || !strings.EqualFold(first, name) {
			continue
		}
		below = append(below, rest)
	}
	return below
}

func (i Inside) has(
	name string,
) bool {
	return slices.ContainsFunc(i, func(folder string) bool { return strings.EqualFold(folder, name) })
}

func (i Inside) Outermost() Inside {
	return slices.DeleteFunc(slices.Clone(i), i.holds)
}

func (i Inside) holds(
	folder string,
) bool {
	return slices.ContainsFunc(i, func(other string) bool { return len(In(other, []string{folder})) > 0 })
}

func (i Inside) HasOthers(
	dir string,
	isIgnored func(name string) bool,
) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look into folder: %w", err)
	}
	for _, entry := range entries {
		if isIgnored(entry.Name()) || i.has(entry.Name()) {
			continue
		}
		hasOthers, err := i.below(entry.Name()).isOther(filepath.Join(dir, entry.Name()), isIgnored)
		if err != nil || hasOthers {
			return hasOthers, err
		}
	}
	return false, nil
}

func (i Inside) isOther(
	path string,
	isIgnored func(name string) bool,
) (bool, error) {
	if len(i) == 0 {
		return true, nil
	}
	return i.HasOthers(path, isIgnored)
}

func (i Inside) RemoveOthers(
	dir string,
) error {
	if len(i) == 0 {
		return os.RemoveAll(dir)
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(dir)
	failures := []error{err}
	for _, entry := range entries {
		failures = append(failures, i.removeOther(dir, entry.Name()))
	}
	return errors.Join(failures...)
}

func (i Inside) removeOther(
	dir string,
	name string,
) error {
	if i.has(name) {
		return nil
	}
	return i.below(name).RemoveOthers(filepath.Join(dir, name))
}
