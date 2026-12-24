package recording

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const copiedSuffix = olderSuffix + "-"

type copied struct {
	suffix string
	from   int64
	to     int64
}

func copiedFrom(
	from int64,
) copied {
	return copied{suffix: copiedSuffix + strconv.FormatInt(from, 10), from: from, to: from}
}

func copiedIn(
	root *os.Root,
	run string,
) (found copied, isThere bool, err error) {
	entries, err := os.ReadDir(root.Name())
	if err != nil {
		return copied{}, false, fmt.Errorf("recording: folder: %w", err)
	}
	for _, entry := range entries {
		at, isCopy := strings.CutPrefix(entry.Name(), run+copiedSuffix)
		from, err := strconv.ParseInt(at, 10, 64)
		if !isCopy || err != nil {
			continue
		}
		found, isThere = copiedFrom(from), true
	}
	if !isThere {
		return copied{}, false, nil
	}
	size, err := sizeOf(root, run+found.suffix)
	found.to += size
	return found, true, err
}

func (c copied) isStillIn(
	root *os.Root,
	run string,
) (bool, error) {
	size, err := sizeOf(root, run+currentSuffix)
	if err != nil || size < c.to {
		return false, err
	}
	current, err := root.Open(run + currentSuffix)
	if err != nil {
		return false, fmt.Errorf("recording: open: %w", err)
	}
	defer func() { _ = current.Close() }()
	kept, err := root.Open(run + c.suffix)
	if err != nil {
		return false, fmt.Errorf("recording: open: %w", err)
	}
	defer func() { _ = kept.Close() }()

	same, err := isSame(io.NewSectionReader(current, c.from, c.to-c.from), kept)
	if err != nil {
		return false, fmt.Errorf("recording: compare: %w", err)
	}
	return same, nil
}

func isSame(
	one io.Reader,
	other io.Reader,
) (bool, error) {
	mine, theirs := make([]byte, block), make([]byte, block)
	for {
		size, err := io.ReadFull(one, mine)
		isOver := err == io.EOF || err == io.ErrUnexpectedEOF
		if err != nil && !isOver {
			return false, err
		}
		if _, err := io.ReadFull(other, theirs[:size]); err != nil {
			return false, err
		}
		if isOver || !bytes.Equal(mine[:size], theirs[:size]) {
			return bytes.Equal(mine[:size], theirs[:size]), nil
		}
	}
}
