package recording

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func (r *recording) Move(
	folder string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	moved, err := r.rename([]string{currentSuffix, olderSuffix, labelSuffix}, r.folder, folder)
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

func (r *recording) Remove() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return ignoreMissing(err)
	}
	defer func() { _ = root.Close() }()

	r.isRemoved = true
	return errors.Join(
		removeIfPresent(root, r.name+copySuffix),
		removeIfPresent(root, r.name+olderSuffix),
		removeIfPresent(root, r.name+labelSuffix),
		removeIfPresent(root, r.name+currentSuffix),
	)
}
