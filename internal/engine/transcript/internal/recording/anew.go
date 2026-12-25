package recording

import (
	"errors"
	"fmt"
	"os"
)

const mostPasses = 16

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

	half := copiedFrom(r.count+1, start-v.split())
	half.to, err = appendTo(root, r.name+copySuffix, r.name+currentSuffix, half.from, v.size()-half.from)
	if err == nil {
		err = root.Rename(r.name+copySuffix, r.name+half.suffix)
	}
	if err != nil {
		return copied{}, errors.Join(err, removeIfPresent(root, r.name+copySuffix))
	}
	r.count = half.count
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
	current, err := openToEmpty(root, r.name+currentSuffix)
	if err != nil {
		return false, errors.Join(err, r.settle(root))
	}
	defer func() { _ = current.Close() }()

	v, half, err := r.addRest(root, before, half)
	isEmptiedMeanwhile := v.base != before.base
	if err != nil || isEmptiedMeanwhile {
		return false, errors.Join(err, r.settle(root))
	}
	return r.begin(root, current, v, half)
}

func (r *recording) addRest(
	root *os.Root,
	before view,
	half copied,
) (now view, added copied, err error) {
	for range mostPasses {
		now, err = r.look()
		hasNothingToAdd := now.base != before.base || now.size() <= half.to
		if err != nil || hasNothingToAdd {
			return now, half, err
		}
		half, err = r.addPass(root, half)
		if err != nil {
			return now, half, err
		}
	}
	now, err = r.look()
	isRestToBeCut := now.base != before.base || now.size()-half.to > r.half
	if err != nil || isRestToBeCut {
		return now, half, err
	}
	added, err = r.addPass(root, half)
	return now, added, err
}

func (r *recording) addPass(
	root *os.Root,
	half copied,
) (copied, error) {
	end, err := appendTo(root, r.name+half.suffix, r.name+currentSuffix, half.to, r.half)
	half.to = end
	if err != nil {
		return half, fmt.Errorf("recording: older half: %w", err)
	}
	return half, nil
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
	nothing := copiedFrom(r.count+1, v.size())
	current, err := openToEmpty(root, r.name+currentSuffix)
	if err != nil {
		return false, err
	}
	defer func() { _ = current.Close() }()

	if err := create(root, r.name+nothing.suffix); err != nil {
		return false, err
	}
	r.count, r.strays = nothing.count, append(r.strays, nothing.suffix)
	return r.begin(root, current, v, nothing)
}

func (r *recording) begin(
	root *os.Root,
	current *os.File,
	v view,
	half copied,
) (hasTrimmed bool, err error) {
	if err := current.Truncate(0); err != nil {
		return false, errors.Join(fmt.Errorf("recording: empty: %w", err), r.settle(root))
	}
	r.replaceOlder(half.suffix)
	r.oldest, r.olderEnd, r.base = v.base+half.from, v.base+half.to, v.base+max(v.size(), half.to)
	r.seen = 0
	return true, r.settle(root)
}
