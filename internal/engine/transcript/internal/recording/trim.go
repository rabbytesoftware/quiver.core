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

	copyErr := r.replaceOlder(root, size)
	if err := empty(root, r.name+currentSuffix); err != nil {
		return errors.Join(copyErr, err)
	}
	r.base += size
	if r.olderEnd < r.base {
		r.oldest, r.olderEnd = r.base, r.base
	}
	return copyErr
}

func (r *recording) replaceOlder(
	root *os.Root,
	size int64,
) error {
	end := r.base + size
	noteErr := r.noteLabel(root, label{Dropped: r.label.Dropped, Repeated: size})
	start, err := r.readable(end-r.half, end)
	if err == nil {
		err = copyEnd(root, r.name+currentSuffix, r.name+copySuffix, size, end-start)
	}
	if err == nil {
		err = root.Rename(r.name+copySuffix, r.name+olderSuffix)
	}
	if err != nil {
		r.oldest, r.olderEnd = r.base, r.base
		return errors.Join(
			noteErr,
			fmt.Errorf("recording: older half: %w", err),
			removeIfPresent(root, r.name+copySuffix),
			removeIfPresent(root, r.name+olderSuffix),
		)
	}
	r.oldest, r.olderEnd = start, end
	return noteErr
}

func (r *recording) noteDropped() error {
	isRepeating := r.olderEnd > r.base
	isNoted := r.label.Dropped && r.label.Repeated == 0
	if isNoted || isRepeating || !r.hasDropped() {
		return nil
	}

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	return r.noteLabel(root, label{Dropped: true})
}

func (r *recording) noteLabel(
	root *os.Root,
	noted label,
) error {
	noted.Run, noted.Writers = r.label.Run, r.label.Writers
	if err := note.Write(root, r.name+labelSuffix, noted); err != nil {
		return fmt.Errorf("recording: label: %w", err)
	}
	r.label = noted
	return nil
}

func (r *recording) hasDropped() bool {
	return r.label.Dropped || r.isCut || r.oldest > 0
}
