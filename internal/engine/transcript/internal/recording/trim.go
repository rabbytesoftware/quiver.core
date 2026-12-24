package recording

import (
	"errors"
	"fmt"
	"os"
)

func (r *recording) Tick() (hasTrimmed bool, err error) {
	r.work.Lock()
	defer r.work.Unlock()
	defer r.wake()

	size, err := r.currentSize()
	if err != nil || size <= r.half {
		return false, ignoreMissing(err)
	}
	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return false, fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	return r.trim(root, size)
}

func (r *recording) trim(
	root *os.Root,
	size int64,
) (hasTrimmed bool, err error) {
	if err := r.settleAlone(root); err != nil {
		return false, err
	}
	half, err := r.copyEnd(root, size)
	if err == nil {
		return r.beginAfter(root, half)
	}
	hasTrimmed, dropErr := r.beginAfterNothing(root)
	return hasTrimmed, errors.Join(fmt.Errorf("recording: older half: %w", err), dropErr)
}

func (r *recording) settleAlone(
	root *os.Root,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settle(root)
}

func (r *recording) copyEnd(
	root *os.Root,
	size int64,
) (copied, error) {
	end := r.base + size
	start, err := r.readable(end-r.half, end)
	if err != nil {
		return copied{}, err
	}
	if err := removeIfPresent(root, r.name+copySuffix); err != nil {
		return copied{}, err
	}

	half := copiedFrom(start - r.base)
	half.to, err = appendTo(root, r.name+copySuffix, r.name+currentSuffix, half.from, size-half.from)
	if err == nil {
		err = root.Rename(r.name+copySuffix, r.name+half.suffix)
	}
	if err != nil {
		return copied{}, errors.Join(err, removeIfPresent(root, r.name+copySuffix))
	}
	return half, nil
}

func (r *recording) beginAfter(
	root *os.Root,
	half copied,
) (hasTrimmed bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	size, err := r.currentSize()
	if err != nil {
		return false, errors.Join(err, removeIfPresent(root, r.name+half.suffix))
	}
	r.stray = half.suffix
	half.to, err = appendTo(root, r.name+half.suffix, r.name+currentSuffix, half.to, max(size-half.to, r.half))
	if err != nil {
		return false, errors.Join(fmt.Errorf("recording: older half: %w", err), r.settle(root))
	}
	return r.begin(root, half)
}

func (r *recording) beginAfterNothing(
	root *os.Root,
) (hasTrimmed bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	size, err := r.currentSize()
	if err != nil {
		return false, err
	}
	nothing := copiedFrom(size)
	if err := create(root, r.name+nothing.suffix); err != nil {
		return false, err
	}
	r.stray = nothing.suffix
	return r.begin(root, nothing)
}

func (r *recording) begin(
	root *os.Root,
	half copied,
) (hasTrimmed bool, err error) {
	if err := empty(root, r.name+currentSuffix); err != nil {
		return false, errors.Join(err, r.settle(root))
	}
	r.oldest, r.base = r.base+half.from, r.base+half.to
	r.older, r.stray = half.suffix, ""
	return true, r.settle(root)
}
