package recording

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *recording) Move(
	folder string,
) error {
	r.work.Lock()
	defer r.work.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	moved, err := r.rename(r.suffixes(), r.folder, folder)
	if err != nil {
		_, backErr := r.rename(moved, folder, r.folder)
		return fmt.Errorf("recording: move: %w", errors.Join(err, backErr))
	}
	r.folder = folder
	return nil
}

func (r *recording) rename(
	suffixes []string,
	from string,
	to string,
) (moved []string, err error) {
	for _, suffix := range suffixes {
		err := os.Rename(filepath.Join(from, r.name+suffix), filepath.Join(to, r.name+suffix))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return moved, err
		}
		moved = append(moved, suffix)
	}
	return moved, nil
}

func (r *recording) RemoveUnwritten(
	isRunning func(
		process domainRuntime.ProcessID,
	) bool,
) (isGone bool, err error) {
	if !r.work.TryLock() {
		return false, nil
	}
	defer r.work.Unlock()
	if slices.ContainsFunc(r.label.Writers, isRunning) {
		return false, nil
	}
	err = r.remove()
	return err == nil, err
}

func (r *recording) remove() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return ignoreMissing(err)
	}
	defer func() { _ = root.Close() }()

	if err := removeIfPresent(root, r.name+currentSuffix); err != nil {
		return err
	}
	for _, suffix := range append(r.suffixes(), copySuffix) {
		err = errors.Join(err, removeIfPresent(root, r.name+suffix))
	}
	return err
}
