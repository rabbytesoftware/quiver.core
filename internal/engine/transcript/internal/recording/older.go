package recording

import (
	"fmt"
	"log/slog"
	"os"
	"slices"
)

func (r *recording) findOlder(
	root *os.Root,
) error {
	info, err := root.Stat(r.name + olderSuffix)
	if ignoreMissing(err) != nil {
		return fmt.Errorf("recording: size: %w", err)
	}
	if err == nil {
		r.older, r.base = olderSuffix, info.Size()
	}

	last, isThere, err := copiedIn(root, r.name)
	if err != nil || !isThere {
		return err
	}
	return r.takeCopy(root, last)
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
		r.older, r.base = last.suffix, last.to-last.from
		return nil
	}
	r.base = 0
	if err := empty(root, r.name+last.suffix); err != nil {
		slog.Warn("recording: a copy that isn't needed stays for now", "run", r.run, "err", err)
		r.older, r.stray = olderSuffix, last.suffix
		return nil
	}
	r.older = last.suffix
	return nil
}

func (r *recording) settle(
	root *os.Root,
) error {
	if err := r.removeStray(root); err != nil {
		return err
	}
	if r.older == "" || r.older == olderSuffix {
		return nil
	}
	if err := root.Rename(r.name+r.older, r.name+olderSuffix); err != nil {
		return fmt.Errorf("recording: older half: %w", err)
	}
	r.older = olderSuffix
	return nil
}

func (r *recording) removeStray(
	root *os.Root,
) error {
	if r.stray == "" {
		return nil
	}
	if err := removeIfPresent(root, r.name+r.stray); err != nil {
		return err
	}
	r.stray = ""
	return nil
}

func (r *recording) suffixes() []string {
	all := []string{currentSuffix, olderSuffix, labelSuffix}
	for _, suffix := range []string{r.older, r.stray} {
		if suffix == "" || slices.Contains(all, suffix) {
			continue
		}
		all = append(all, suffix)
	}
	return all
}
