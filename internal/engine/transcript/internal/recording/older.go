package recording

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"
)

func (r *recording) findOlder(
	root *os.Root,
) error {
	named, err := r.takeNamed(root)
	if err != nil {
		return err
	}
	copies, err := copiesIn(root, r.name)
	if err != nil || len(copies) == 0 {
		return err
	}
	newest := len(copies) - 1
	for _, earlier := range copies[:newest] {
		r.strays = append(r.strays, earlier.suffix)
	}
	last := copies[newest]
	if last.at.Before(named) {
		r.strays = append(r.strays, last.suffix)
		return nil
	}
	return r.takeCopy(root, last)
}

func (r *recording) takeNamed(
	root *os.Root,
) (at time.Time, err error) {
	info, err := root.Stat(r.name + olderSuffix)
	if ignoreMissing(err) != nil {
		return time.Time{}, fmt.Errorf("recording: size: %w", err)
	}
	if err != nil || !info.Mode().IsRegular() {
		return time.Time{}, nil
	}
	r.older = olderSuffix
	r.keepOlder(info.Size())
	return info.ModTime(), nil
}

func (r *recording) takeCopy(
	root *os.Root,
	last copied,
) error {
	size, err := sizeOf(root, r.name+currentSuffix)
	if err != nil {
		return err
	}
	isEmptied := size < last.to
	if isEmptied {
		r.older = last.suffix
		r.keepOlder(last.to - last.from)
		return nil
	}
	r.keepOlder(0)
	if err := empty(root, r.name+last.suffix); err != nil {
		slog.Warn("recording: a copy that isn't needed stays for now", "run", r.run, "err", err)
		r.older, r.strays = olderSuffix, append(r.strays, last.suffix)
		return nil
	}
	r.older = last.suffix
	return nil
}

func (r *recording) keepOlder(
	size int64,
) {
	r.olderEnd, r.base = size, size
}

func (r *recording) replaceOlder(
	next string,
) {
	r.strays = slices.DeleteFunc(r.strays, func(
		suffix string,
	) bool {
		return suffix == next
	})
	if r.isWaitingForItsName() {
		r.strays = append(r.strays, r.older)
	}
	r.older = next
}

func (r *recording) isWaitingForItsName() bool {
	return r.older != "" && r.older != olderSuffix
}

func (r *recording) settle(
	root *os.Root,
) error {
	err := r.removeStrays(root)
	if !r.isWaitingForItsName() {
		return err
	}
	if renameErr := root.Rename(r.name+r.older, r.name+olderSuffix); renameErr != nil {
		return errors.Join(err, fmt.Errorf("recording: older half: %w", renameErr))
	}
	r.older = olderSuffix
	return err
}

func (r *recording) removeStrays(
	root *os.Root,
) error {
	var failed []error
	r.strays = slices.DeleteFunc(r.strays, func(
		suffix string,
	) bool {
		err := removeIfPresent(root, r.name+suffix)
		failed = append(failed, err)
		return err == nil
	})
	return errors.Join(failed...)
}

func (r *recording) suffixes() []string {
	all := append([]string{currentSuffix, olderSuffix, labelSuffix}, r.strays...)
	if r.isWaitingForItsName() {
		all = append(all, r.older)
	}
	return all
}
