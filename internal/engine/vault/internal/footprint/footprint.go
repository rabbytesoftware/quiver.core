package footprint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type MovedOut func(
	ctx context.Context,
	workDir string,
) ([]string, error)

type footprint struct {
	stopped func() error
	root    string
	bytes   int64
	files   int
}

func Total(
	ctx context.Context,
	workDir string,
	movedOut []MovedOut,
) (bytes int64, files int, err error) {
	folders := []string{workDir}
	for _, ask := range movedOut {
		moved, err := ask(ctx, workDir)
		if err != nil {
			return 0, 0, fmt.Errorf("moved out of %s: %w", workDir, err)
		}
		folders = append(folders, moved...)
	}
	for _, folder := range folders {
		size, count, err := Count(ctx, folder)
		if err != nil {
			return 0, 0, err
		}
		bytes += size
		files += count
	}
	return bytes, files, nil
}

func Count(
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
