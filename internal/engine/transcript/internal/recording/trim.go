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
	if r.isRemoved {
		return nil
	}
	return errors.Join(r.trim(), r.trouble, r.noteDropped())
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

	repeatedErr := r.removeRepeated(root)
	noteErr := r.noteLabel(root, label{Dropped: r.label.Dropped, Repeated: size})
	r.trouble = errors.Join(repeatedErr, r.beginHalf(root, size))
	return noteErr
}

func (r *recording) removeRepeated(
	root *os.Root,
) error {
	if r.olderEnd <= r.base {
		return nil
	}
	return r.removeOlder(root)
}

func (r *recording) removeOlder(
	root *os.Root,
) error {
	r.oldest, r.olderEnd = r.base, r.base
	return removeIfPresent(root, r.name+olderSuffix)
}

func (r *recording) beginHalf(
	root *os.Root,
	size int64,
) error {
	end := r.base + size
	start, err := r.readable(end-r.half, end)
	if err == nil {
		err = copyEnd(root, r.name+currentSuffix, r.name+copySuffix, size, end-start)
	}
	if err != nil {
		err = fmt.Errorf("recording: older half: %w", err)
		return errors.Join(err, removeIfPresent(root, r.name+copySuffix), r.removeOlder(root), r.empty(root, size))
	}
	isNoted := r.label.Repeated == size
	if !isNoted {
		return r.emptyThenKeep(root, start, size)
	}
	return errors.Join(r.keep(root, start, end), r.empty(root, size))
}

func (r *recording) emptyThenKeep(
	root *os.Root,
	start int64,
	size int64,
) error {
	if err := r.empty(root, size); err != nil {
		return errors.Join(err, removeIfPresent(root, r.name+copySuffix))
	}
	return r.keep(root, start, r.base)
}

func (r *recording) empty(
	root *os.Root,
	size int64,
) error {
	if err := empty(root, r.name+currentSuffix); err != nil {
		return err
	}
	r.base += size
	if r.olderEnd < r.base {
		r.oldest, r.olderEnd = r.base, r.base
	}
	return nil
}

func (r *recording) keep(
	root *os.Root,
	start int64,
	end int64,
) error {
	if err := root.Rename(r.name+copySuffix, r.name+olderSuffix); err != nil {
		err = fmt.Errorf("recording: older half: %w", err)
		return errors.Join(err, removeIfPresent(root, r.name+copySuffix), r.removeOlder(root))
	}
	r.oldest, r.olderEnd = start, end
	return nil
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
