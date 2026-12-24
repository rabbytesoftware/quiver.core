package scratch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/google/uuid"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
)

const (
	prefix         = "repository-"
	claimSuffix    = ".lock"
	folderMode     = 0o700
	objectCache    = 4 * cache.MiByte
	largestInCache = 1 << 20
)

type Scratch interface {
	storer.EncodedObjectStorer
	Take(
		pack io.Reader,
	) error
	Remove() error
}

type scratch struct {
	*filesystem.Storage
	folder string
	disk   *disk
	limit  int64
	claim  io.Closer
}

func New(
	parent string,
	limit int64,
	ended func() error,
) (Scratch, error) {
	folder := filepath.Join(parent, prefix+uuid.NewString())
	claim, err := filelock.TryHold(folder + claimSuffix)
	if err != nil {
		return nil, fmt.Errorf("scratch: %w", err)
	}
	if err := os.Mkdir(folder, folderMode); err != nil {
		return nil, errors.Join(fmt.Errorf("scratch: %w", err), letGo(folder, claim))
	}
	d := &disk{Filesystem: osfs.New(folder), budget: &budget{limit: limit, ended: ended}}
	options := filesystem.Options{LargeObjectThreshold: largestInCache}
	return &scratch{
		Storage: filesystem.NewStorageWithOptions(d, cache.NewObjectLRU(objectCache), options),
		folder:  folder,
		disk:    d,
		limit:   limit,
		claim:   claim,
	}, nil
}

func (s *scratch) Remove() error {
	if err := errors.Join(s.disk.closeAll(), os.RemoveAll(s.folder), letGo(s.folder, s.claim)); err != nil {
		return fmt.Errorf("scratch: %w", err)
	}
	return nil
}

func letGo(
	folder string,
	claim io.Closer,
) error {
	return errors.Join(claim.Close(), os.Remove(folder+claimSuffix))
}
