package workfs

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const AsideSuffix = ".quiver-old"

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

func Swap(
	staged string,
	dest string,
	aside string,
	rename func(
		from string,
		to string,
	) error,
) error {
	err := rename(dest, aside)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("move %s aside: %w", dest, Explained(err))
	}
	isAside := err == nil

	err = rename(staged, dest)
	if err == nil {
		return nil
	}
	refusal := fmt.Errorf("move %s into place: %w", dest, Explained(err))
	if !isAside {
		return refusal
	}
	return errors.Join(refusal, rename(aside, dest))
}
