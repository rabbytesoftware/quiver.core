package recording

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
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

	if err := r.moveTo(folder); err != nil {
		return fmt.Errorf("recording: move: %w", err)
	}
	r.folder = folder
	return nil
}

func (r *recording) moveTo(
	folder string,
) error {
	suffixes := r.suffixes()
	linked, err := r.each(suffixes, r.linkOnce, r.folder, folder)
	if err == nil {
		r.leaveNames(suffixes)
		return nil
	}
	err = errors.Join(err, r.unlink(linked, folder))
	if !cannotLink(err) {
		return err
	}
	return r.copyAndRename(folder)
}

func (r *recording) copyAndRename(
	folder string,
) error {
	beside := r.suffixes()[1:]
	_, err := r.each(beside, copyFile, r.folder, folder)
	if err == nil {
		err = r.rename(r.pathIn(r.folder), r.pathIn(folder))
	}
	if err != nil {
		return errors.Join(err, r.unlink(beside, folder))
	}
	r.leaveNames(beside)
	return nil
}

func (r *recording) pathIn(
	folder string,
) string {
	return filepath.Join(folder, r.name+currentSuffix)
}

func (r *recording) leaveNames(
	suffixes []string,
) {
	if err := r.unlink(suffixes, r.folder); err != nil {
		slog.Warn("recording: moved, but its files are still under the old name too", "run", r.name, "err", err)
	}
}

func cannotLink(
	err error,
) bool {
	_, isRefused := errors.AsType[*os.LinkError](err)
	return isRefused && !errors.Is(err, fs.ErrExist)
}

func (r *recording) each(
	suffixes []string,
	do func(
		from string,
		to string,
	) error,
	from string,
	to string,
) (done []string, err error) {
	for _, suffix := range suffixes {
		err := do(filepath.Join(from, r.name+suffix), filepath.Join(to, r.name+suffix))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return done, err
		}
		done = append(done, suffix)
	}
	return done, nil
}

func (r *recording) unlink(
	suffixes []string,
	folder string,
) (err error) {
	for _, suffix := range suffixes {
		err = errors.Join(err, ignoreMissing(os.Remove(filepath.Join(folder, r.name+suffix))))
	}
	return err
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
