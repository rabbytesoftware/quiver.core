package recording

import (
	"bytes"
	"fmt"
	"io"
	"os"
)

func (r *recording) leaveOutRepeated(
	root *os.Root,
	older int64,
) error {
	repeated := r.label.Repeated
	if repeated == 0 {
		return nil
	}
	size, err := sizeOf(root, r.name+currentSuffix)
	if err != nil {
		return err
	}
	r.isCut = older > 0 || size < repeated
	isImpossible := older == 0 || older > repeated || size < repeated
	if isImpossible {
		return nil
	}

	kept, err := sectionOf(root, r.name+olderSuffix, 0, older)
	if err != nil {
		return err
	}
	again, err := sectionOf(root, r.name+currentSuffix, repeated-older, older)
	if err != nil {
		return err
	}
	if bytes.Equal(kept, again) {
		r.base, r.oldest, r.olderEnd = 0, repeated-older, repeated
	}
	return nil
}

func sectionOf(
	root *os.Root,
	name string,
	offset int64,
	length int64,
) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("recording: open: %w", err)
	}
	defer func() { _ = file.Close() }()

	text, err := io.ReadAll(io.NewSectionReader(file, offset, length))
	if err != nil {
		return nil, fmt.Errorf("recording: read: %w", err)
	}
	return text, nil
}
