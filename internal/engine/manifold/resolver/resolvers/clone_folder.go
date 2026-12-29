package resolvers

import (
	"errors"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/osfs"
)

type cloneFolder struct {
	billy.Filesystem
	left   atomic.Int64
	ended  func() error
	opened []billy.File
}

func newCloneFolder(
	parent string,
	limit int64,
	ended func() error,
) (*cloneFolder, error) {
	path, err := os.MkdirTemp(parent, "repository-")
	if err != nil {
		return nil, fmt.Errorf("resolver: make a folder for the clone: %w", err)
	}
	folder := &cloneFolder{Filesystem: osfs.New(path), ended: ended}
	folder.left.Store(limit)
	return folder, nil
}

func (c *cloneFolder) TempFile(
	dir string,
	prefix string,
) (billy.File, error) {
	return c.keep(c.Filesystem.TempFile(dir, prefix))
}

func (c *cloneFolder) Open(
	name string,
) (billy.File, error) {
	return c.keep(c.Filesystem.Open(name))
}

func (c *cloneFolder) keep(
	opened billy.File,
	err error,
) (billy.File, error) {
	if err != nil {
		return nil, err
	}
	c.opened = append(c.opened, opened)
	return &cloneFile{File: opened, folder: c}, nil
}

func (c *cloneFolder) remove() error {
	failures := make([]error, 0, len(c.opened)+1)
	for _, opened := range c.opened {
		failures = append(failures, closeLeftOpen(opened))
	}
	return errors.Join(append(failures, os.RemoveAll(c.Root()))...)
}

func closeLeftOpen(
	opened billy.File,
) error {
	err := opened.Close()
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}
