package recording

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const copiedSuffix = olderSuffix + "-"

type copied struct {
	suffix string
	from   int64
	to     int64
	at     time.Time
}

func copiedFrom(
	from int64,
) copied {
	return copied{suffix: copiedSuffix + strconv.FormatInt(from, 10), from: from, to: from}
}

func copiesIn(
	root *os.Root,
	run string,
) ([]copied, error) {
	entries, err := os.ReadDir(root.Name())
	if err != nil {
		return nil, fmt.Errorf("recording: folder: %w", err)
	}
	var found []copied
	var failed []error
	for _, entry := range entries {
		at, isCopy := strings.CutPrefix(entry.Name(), run+copiedSuffix)
		from, err := strconv.ParseInt(at, 10, 64)
		if !isCopy || err != nil {
			continue
		}
		one, err := copiedFrom(from).asIn(root, run)
		found, failed = append(found, one), append(failed, err)
	}
	slices.SortFunc(found, oldestFirst)
	return found, errors.Join(failed...)
}

func oldestFirst(
	a copied,
	b copied,
) int {
	return a.at.Compare(b.at)
}

func (c copied) asIn(
	root *os.Root,
	run string,
) (copied, error) {
	info, err := root.Stat(run + c.suffix)
	if err != nil {
		return c, fmt.Errorf("recording: size: %w", err)
	}
	c.to, c.at = c.from+info.Size(), info.ModTime()
	return c, nil
}
