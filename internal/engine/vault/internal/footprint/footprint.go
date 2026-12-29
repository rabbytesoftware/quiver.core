package footprint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type Footprint interface {
	Count(
		ctx context.Context,
		path string,
	) (bytes int64, files int, err error)
}

type footprint struct{}

func New() Footprint {
	return footprint{}
}

func (footprint) Count(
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
	w := &walk{stopped: ctx.Err, root: target}
	if err := filepath.WalkDir(target, w.visit); err != nil {
		return 0, 0, fmt.Errorf("count %s: %w", root, err)
	}
	return w.bytes, w.files, nil
}
