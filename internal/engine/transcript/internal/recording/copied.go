package recording

import (
	"fmt"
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
