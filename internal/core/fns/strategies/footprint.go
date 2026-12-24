package strategies

import (
	"context"
	"io/fs"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/errors"
)

type footprint struct {
	stopped func() error
	bytes   int64
	files   int
}

func Footprint(
	ctx context.Context,
	path string,
) (bytes int64, files int, err error) {
	root := filepath.Clean(path)
	if target, linkErr := filepath.EvalSymlinks(root); linkErr == nil {
		root = target
	}
	f := &footprint{stopped: ctx.Err}
	if err := filepath.WalkDir(root, f.visit); err != nil {
		return 0, 0, errors.Op("Footprint", root, err)
	}
	return f.bytes, f.files, nil
}

func (f *footprint) visit(
	_ string,
	entry fs.DirEntry,
	unreadable error,
) error {
	if err := f.stopped(); err != nil {
		return err
	}
	if unreadable != nil || entry.IsDir() {
		return nil
	}
	info, err := entry.Info()
	if err != nil {
		return nil
	}
	f.bytes += info.Size()
	f.files++
	return nil
}
