package recording

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
)

func (r *recording) findOlder(
	root *os.Root,
) error {
	copies, err := copiesIn(root, r.name)
	if err != nil {
		return err
	}
	if len(copies) == 0 {
		return r.takeNamed(root)
	}
	newest := len(copies) - 1
	for _, earlier := range copies[:newest] {
		r.strays = append(r.strays, earlier.suffix)
	}
	r.count = copies[newest].count
	return r.takeCopy(root, copies[newest])
}

func (r *recording) takeNamed(
	root *os.Root,
) error {
	info, err := root.Stat(r.name + olderSuffix)
	if ignoreMissing(err) != nil {
		return fmt.Errorf("recording: size: %w", err)
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	r.older = olderSuffix
	r.keepOlder(info.Size())
	return nil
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
	if err != nil || !r.isWaitingForItsName() {
		return err
	}
	if err := root.Rename(r.name+r.older, r.name+olderSuffix); err != nil {
		return fmt.Errorf("recording: older half: %w", err)
	}
	r.older = olderSuffix
	return nil
}

func (r *recording) removeStrays(
	root *os.Root,
) (failed error) {
	r.strays = slices.DeleteFunc(r.strays, func(
		suffix string,
	) bool {
		err := removeIfPresent(root, r.name+suffix)
		failed = errors.Join(failed, err)
		return err == nil
	})
	return failed
}

func (r *recording) suffixes() []string {
	all := append([]string{currentSuffix, olderSuffix, labelSuffix}, r.strays...)
	if r.isWaitingForItsName() {
		all = append(all, r.older)
	}
	return all
}
