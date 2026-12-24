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

	v, err := r.lookLocked()
	if err != nil {
		return false, ignoreMissing(err)
	}
	isUnmarked := v.hasGap() && v.older == ""
	if v.size() <= r.half && !isUnmarked {
		return false, nil
	}
	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return false, fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	if isUnmarked {
		return r.markCut(root)
	}
	return r.trim(root)
}

func (r *recording) lookLocked() (view, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, err := r.look()
	isFull := v.size() > r.half
	r.hasFailed = r.hasFailed && (isFull || err != nil)
	return v, err
}

func (r *recording) markCut(
	root *os.Root,
) (isMarked bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := create(root, r.name+olderSuffix); err != nil {
		return false, err
	}
	r.older = olderSuffix
	return true, nil
}

func (r *recording) trim(
	root *os.Root,
) (hasTrimmed bool, err error) {
	settleErr := r.settleLocked(root)
	hasTrimmed, err = r.startAnew(root)
	return hasTrimmed, errors.Join(settleErr, err)
}

func (r *recording) settleLocked(
	root *os.Root,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settle(root)
}
