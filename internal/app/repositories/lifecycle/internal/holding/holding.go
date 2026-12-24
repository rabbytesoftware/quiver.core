package holding

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Holding interface {
	Folder(
		ns domain.Namespace,
	) string
	Sweep(
		queue downloadjob.Queue,
	) error
}

type holding struct {
	root string
}

func New(
	root string,
) Holding {
	return &holding{root: root}
}

func (h *holding) Folder(
	ns domain.Namespace,
) string {
	return filepath.Join(h.root, vault.FolderName(ns))
}

func (h *holding) Sweep(
	queue downloadjob.Queue,
) error {
	folders, err := os.ReadDir(h.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the downloads folder: %w", err)
	}
	owned := ownedFolders(queue)
	var failures []error
	for _, folder := range folders {
		path := filepath.Join(h.root, folder.Name())
		if slices.Contains(owned, path) {
			continue
		}
		failures = append(failures, os.RemoveAll(path))
	}
	return errors.Join(failures...)
}

func ownedFolders(
	queue downloadjob.Queue,
) []string {
	seen := make(map[domain.Namespace]bool, len(queue.Jobs))
	owned := make([]string, 0, len(queue.Jobs))
	for _, job := range queue.Jobs {
		keeps := !job.Stage.Finished() || job.Stage == downloadjob.StageFailed
		isLatest := !seen[job.Namespace]
		seen[job.Namespace] = true
		if !keeps || !isLatest {
			continue
		}
		owned = append(owned, job.Holding)
	}
	return owned
}
