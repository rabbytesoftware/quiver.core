package holding

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Holding interface {
	Manifests
	Folder(
		ns domain.Namespace,
	) string
	Claim(
		job downloadjob.Job,
	) error
	Drop(
		ns domain.Namespace,
	) error
	Sweep(
		queue downloadjob.Queue,
	) error
}

type holding struct {
	*manifests

	root string
}

func New(
	root string,
) Holding {
	folderOf := func(ns domain.Namespace) string { return filepath.Join(root, vault.FolderName(ns)) }
	return &holding{manifests: &manifests{folderOf: folderOf}, root: root}
}

func (h *holding) Folder(
	ns domain.Namespace,
) string {
	return h.folderOf(ns)
}

func (h *holding) Claim(
	job downloadjob.Job,
) error {
	return wizard.ClaimHolding(job.Holding, job.ID+" "+job.Target.Commit)
}

func (h *holding) Drop(
	ns domain.Namespace,
) error {
	return clearFolder(h.Folder(ns))
}

func (h *holding) Sweep(
	queue downloadjob.Queue,
) error {
	folders, err := os.ReadDir(h.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the downloads folder: %w", err)
	}
	latest := latestJobs(queue)
	failures := make([]error, 0, len(folders))
	for _, folder := range folders {
		if !vault.IsFolderName(folder.Name()) {
			continue
		}
		path := filepath.Join(h.root, folder.Name())
		failures = append(failures, sweepFolder(path, latest[path].Stage))
	}
	return errors.Join(failures...)
}

func latestJobs(
	queue downloadjob.Queue,
) map[string]downloadjob.Job {
	latest := make(map[string]downloadjob.Job, len(queue.Jobs))
	for _, job := range queue.Jobs {
		if _, seen := latest[job.Holding]; seen {
			continue
		}
		latest[job.Holding] = job
	}
	return latest
}

func sweepFolder(
	folder string,
	stage downloadjob.Stage,
) error {
	isNeeded := stage != "" && !stage.Finished()
	if isNeeded {
		return nil
	}
	if stage == downloadjob.StageFailed {
		return clearManifests(folder)
	}
	return clearFolder(folder)
}

func clearFolder(
	folder string,
) error {
	return errors.Join(clearManifests(folder), wizard.ClearHolding(folder))
}
