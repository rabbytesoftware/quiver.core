package recording

import (
	"bytes"
	"fmt"
	"os"
)

func (r *recording) settleCopy(
	root *os.Root,
) error {
	copied, err := textOf(root, r.name+copySuffix)
	if err != nil {
		return err
	}
	if len(copied) == 0 {
		return removeIfPresent(root, r.name+copySuffix)
	}
	current, err := textOf(root, r.name+currentSuffix)
	if err != nil {
		return err
	}
	if bytes.Contains(current, copied) {
		return removeIfPresent(root, r.name+copySuffix)
	}
	if err := root.Rename(r.name+copySuffix, r.name+olderSuffix); err != nil {
		return fmt.Errorf("recording: older half: %w", err)
	}
	r.isCut = true
	return nil
}

func textOf(
	root *os.Root,
	name string,
) ([]byte, error) {
	size, err := sizeOf(root, name)
	if err != nil || size == 0 {
		return nil, err
	}
	return sectionOf(root, name, 0, size)
}
