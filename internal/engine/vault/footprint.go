package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type footprint struct {
	stopped func() error
	root    string
	bytes   int64
	files   int
}

func countFiles(
	ctx context.Context,
	path string,
) (bytes int64, files int, err error) {
	root := filepath.Clean(path)
	if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return 0, 0, ctx.Err()
	}
	target, err := filepath.EvalSymlinks(root)
	if err != nil {
		return 0, 0, fmt.Errorf("count %s: %w", root, err)
	}
	f := &footprint{stopped: ctx.Err, root: target}
	if err := filepath.WalkDir(target, f.visit); err != nil {
		return 0, 0, fmt.Errorf("count %s: %w", root, err)
	}
	return f.bytes, f.files, nil
}

func (f *footprint) visit(
	path string,
	entry fs.DirEntry,
	unreadable error,
) error {
	if err := f.stopped(); err != nil {
		return err
	}
	if unreadable != nil && path == f.root {
		return unreadable
	}
	if unreadable != nil || entry.IsDir() {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil
	}
	f.bytes += info.Size()
	f.files++
	return nil
}
