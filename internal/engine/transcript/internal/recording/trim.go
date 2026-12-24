package recording

import (
	"errors"
	"fmt"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/note"
)

func (r *recording) Tick() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.announce()
	return errors.Join(r.trim(), r.noteDropped())
}

func (r *recording) trim() error {
	size, err := r.currentSize()
	if err != nil || size <= r.half {
		return ignoreMissing(err)
	}

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	copied, copyErr := r.replaceOlder(root, size)
	if err := empty(root, r.name+currentSuffix); err != nil {
		return errors.Join(copyErr, err)
	}

	r.base += size
	r.oldest = r.base - copied
	return copyErr
}

func (r *recording) replaceOlder(
	root *os.Root,
	size int64,
) (int64, error) {
	start, err := r.readable(r.base+size-r.half, r.base+size)
	length := r.base + size - start
	if err == nil {
		err = copyEnd(root, r.name+currentSuffix, r.name+copySuffix, size, length)
	}
	if err == nil {
		err = root.Rename(r.name+copySuffix, r.name+olderSuffix)
	}
	if err != nil {
		return 0, errors.Join(
			fmt.Errorf("recording: older half: %w", err),
			removeIfPresent(root, r.name+copySuffix),
			removeIfPresent(root, r.name+olderSuffix),
		)
	}
	return length, nil
}

func (r *recording) noteDropped() error {
	if r.label.Dropped || !r.hasDropped() {
		return nil
	}

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	noted := r.label
	noted.Dropped = true
	if err := note.Write(root, r.name+labelSuffix, noted); err != nil {
		return fmt.Errorf("recording: dropped: %w", err)
	}
	r.label = noted
	return nil
}

func (r *recording) hasDropped() bool {
	return r.label.Dropped || r.oldest > 0
}
