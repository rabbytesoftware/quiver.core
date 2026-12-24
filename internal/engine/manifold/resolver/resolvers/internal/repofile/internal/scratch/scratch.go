package scratch

import (
	"errors"
	"fmt"
	"os"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/storage"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

const (
	pattern     = "repository-"
	objectCache = 4 * cache.MiByte
)

type Scratch struct {
	storage.Storer
	folder string
	disk   *disk
}

func New(
	parent string,
	limit int64,
	ended func() error,
) (*Scratch, error) {
	folder, err := os.MkdirTemp(parent, pattern)
	if err != nil {
		return nil, fmt.Errorf("scratch: %w", err)
	}
	d := &disk{Filesystem: osfs.New(folder), budget: &budget{limit: limit, ended: ended}}
	return &Scratch{
		Storer: filesystem.NewStorage(d, cache.NewObjectLRU(objectCache)),
		folder: folder,
		disk:   d,
	}, nil
}

func (s *Scratch) Remove() error {
	if err := errors.Join(s.disk.closeAll(), os.RemoveAll(s.folder)); err != nil {
		return fmt.Errorf("scratch: %w", err)
	}
	return nil
}
