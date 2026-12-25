package scratch

import (
	"errors"
	"os"
	"sync"

	"github.com/go-git/go-billy/v5"
)

type disk struct {
	billy.Filesystem
	budget *budget
	mu     sync.Mutex
	opened []billy.File
}

func (d *disk) Create(
	name string,
) (billy.File, error) {
	return d.hold(d.Filesystem.Create(name))
}

func (d *disk) Open(
	name string,
) (billy.File, error) {
	return d.hold(d.Filesystem.Open(name))
}

func (d *disk) OpenFile(
	name string,
	flag int,
	perm os.FileMode,
) (billy.File, error) {
	return d.hold(d.Filesystem.OpenFile(name, flag, perm))
}

func (d *disk) TempFile(
	dir string,
	prefix string,
) (billy.File, error) {
	return d.hold(d.Filesystem.TempFile(dir, prefix))
}

func (d *disk) hold(
	opened billy.File,
	err error,
) (billy.File, error) {
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.opened = append(d.opened, opened)
	return &file{File: opened, budget: d.budget}, nil
}

func (d *disk) closeAll() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for _, opened := range d.opened {
		errs = append(errs, unlessClosed(opened.Close()))
	}
	return errors.Join(errs...)
}

func unlessClosed(
	err error,
) error {
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}
