package footprint

import (
	"io/fs"
	"os"
)

type walk struct {
	stopped func() error
	root    string
	bytes   int64
	files   int
}

func (w *walk) visit(
	path string,
	entry fs.DirEntry,
	unreadable error,
) error {
	if err := w.stopped(); err != nil {
		return err
	}
	if unreadable != nil && path == w.root {
		return unreadable
	}
	if unreadable != nil || entry.IsDir() {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil
	}
	w.bytes += info.Size()
	w.files++
	return nil
}
