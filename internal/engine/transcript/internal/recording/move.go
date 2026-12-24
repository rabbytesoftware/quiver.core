package recording

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func (r *recording) Move(
	folder string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.rename(r.folder, folder); err != nil {
		return fmt.Errorf("recording: move: %w", errors.Join(err, r.rename(folder, r.folder)))
	}
	r.folder = folder
	return nil
}

func (r *recording) rename(
	from string,
	to string,
) error {
	for _, suffix := range []string{currentSuffix, olderSuffix, labelSuffix} {
		err := os.Rename(filepath.Join(from, r.name+suffix), filepath.Join(to, r.name+suffix))
		if ignoreMissing(err) != nil {
			return err
		}
	}
	return nil
}

func (r *recording) Remove() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return ignoreMissing(err)
	}
	defer func() { _ = root.Close() }()

	return errors.Join(
		removeIfPresent(root, r.name+copySuffix),
		removeIfPresent(root, r.name+olderSuffix),
		removeIfPresent(root, r.name+labelSuffix),
		removeIfPresent(root, r.name+currentSuffix),
	)
}
