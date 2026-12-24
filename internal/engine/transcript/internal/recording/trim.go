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
	return r.look()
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

func (r *recording) startAnew(
	root *os.Root,
) (hasTrimmed bool, err error) {
	v, err := r.lookLocked()
	if err != nil || v.size() <= r.half {
		return false, err
	}
	half, err := r.copyEnd(root, v)
	isToBeDropped := r.hasFailed && v.size() >= 2*r.half
	r.hasFailed = err != nil && !isToBeDropped
	if err == nil {
		return r.beginAfter(root, v, half)
	}
	err = fmt.Errorf("recording: older half: %w", err)
	if !isToBeDropped {
		return false, err
	}
	hasTrimmed, dropErr := r.beginAfterNothing(root, v)
	return hasTrimmed, errors.Join(err, dropErr)
}

func (r *recording) settleLocked(
	root *os.Root,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settle(root)
}

func (r *recording) copyEnd(
	root *os.Root,
	v view,
) (copied, error) {
	start, err := v.readable(v.end-r.half, v.end)
	if err != nil {
		return copied{}, err
	}
	if err := removeIfPresent(root, r.name+copySuffix); err != nil {
		return copied{}, err
	}

	half := copiedFrom(start - v.split())
	if half.suffix == v.older {
		return copied{}, errNameTaken
	}
	half.to, err = appendTo(root, r.name+copySuffix, r.name+currentSuffix, half.from, v.size()-half.from)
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
	before view,
	half copied,
) (hasTrimmed bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.strays = append(r.strays, half.suffix)
	v, err := r.look()
	isEmptiedMeanwhile := v.base != before.base
	if err != nil || isEmptiedMeanwhile {
		return false, errors.Join(err, r.settle(root))
	}
	half.to, err = appendTo(root, r.name+half.suffix, r.name+currentSuffix, half.to, max(v.size()-half.to, r.half))
	if err != nil {
		return false, errors.Join(fmt.Errorf("recording: older half: %w", err), r.settle(root))
	}
	return r.begin(root, half)
}

func (r *recording) beginAfterNothing(
	root *os.Root,
	before view,
) (hasTrimmed bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, err := r.look()
	isEmptiedMeanwhile := v.base != before.base
	if err != nil || isEmptiedMeanwhile {
		return false, err
	}
	nothing := copiedFrom(v.size())
	if nothing.suffix == v.older {
		return false, errNameTaken
	}
	if err := create(root, r.name+nothing.suffix); err != nil {
		return false, err
	}
	r.strays = append(r.strays, nothing.suffix)
	return r.begin(root, nothing)
}

func (r *recording) begin(
	root *os.Root,
	half copied,
) (hasTrimmed bool, err error) {
	if err := empty(root, r.name+currentSuffix); err != nil {
		return false, errors.Join(err, r.settle(root))
	}
	r.replaceOlder(half.suffix)
	r.oldest, r.olderEnd, r.base = r.base+half.from, r.base+half.to, r.base+half.to
	r.seen = 0
	return true, r.settle(root)
}
