package vault

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

type place struct {
	rel      string
	path     string
	inside   nested.Inside
	spare    bool
	recorded bool
	removing bool
}

func (p place) footprint(
	ctx context.Context,
) (bytes int64, files int, err error) {
	bytes, files, err = fns.Footprint(ctx, p.path)
	if err != nil {
		return 0, 0, err
	}
	for _, folder := range p.inside.Outermost() {
		othersBytes, othersFiles, err := fns.Footprint(ctx, filepath.Join(p.path, filepath.FromSlash(folder)))
		if err != nil {
			return 0, 0, err
		}
		bytes = max(bytes-othersBytes, 0)
		files = max(files-othersFiles, 0)
	}
	return bytes, files, nil
}

func hasExactEntry(
	path string,
) bool {
	entries, err := os.ReadDir(filepath.Dir(path))
	return err == nil && hasEntry(entries, filepath.Base(path))
}

func hasEntry(
	entries []os.DirEntry,
	name string,
) bool {
	for _, entry := range entries {
		if entry.Name() == name {
			return true
		}
	}
	return false
}

func existsExactly(
	root string,
	rel string,
) (bool, error) {
	if !exists(filepath.Join(root, filepath.FromSlash(rel))) {
		return false, nil
	}
	dir := filepath.Clean(root)
	for _, component := range strings.Split(rel, "/") {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("look for an earlier folder: %w", err)
		}
		if !hasEntry(entries, component) {
			return false, nil
		}
		dir = filepath.Join(dir, component)
	}
	return true, nil
}

func exists(
	path string,
) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func removeIfEmpty(
	dir string,
) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	hasFiles, err := nested.Inside{}.HasOthers(dir, isFinderFile)
	if err != nil || hasFiles {
		return false
	}
	removeFinderFiles(dir)
	return os.Remove(dir) == nil
}

func removeFinderFiles(
	dir string,
) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !isFinderFile(entry.Name()) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}

func isFinderFile(
	name string,
) bool {
	return name == ".DS_Store" || (len(name) > 2 && strings.HasPrefix(name, "._"))
}
