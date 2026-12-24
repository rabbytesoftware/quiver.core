package recording

import (
	"fmt"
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
	isStillIn, err := last.isStillIn(root, r.name)
	if err != nil {
		return err
	}
	if isStillIn {
		r.stray = last.suffix
		return nil
	}
	r.older, r.base = last.suffix, last.to-last.from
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
