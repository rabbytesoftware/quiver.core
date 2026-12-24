package recording

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

const copiedSuffix = olderSuffix + "-"

type copied struct {
	suffix string
	count  int64
	from   int64
	to     int64
}

func copiedFrom(
	count int64,
	from int64,
) copied {
	suffix := fmt.Sprintf("%s%d-%d", copiedSuffix, count, from)
	return copied{suffix: suffix, count: count, from: from, to: from}
}

func namedIn(
	name string,
	run string,
) (found copied, isCopy bool) {
	numbers, _ := strings.CutPrefix(name, run+copiedSuffix)
	count, from, _ := strings.Cut(numbers, "-")
	counted, countErr := strconv.ParseInt(count, 10, 64)
	place, placeErr := strconv.ParseInt(from, 10, 64)
	if errors.Join(countErr, placeErr) != nil {
		return copied{}, false
	}
	found = copiedFrom(counted, place)
	return found, run+found.suffix == name
}

func copiesIn(
	root *os.Root,
	run string,
) (found []copied, err error) {
	entries, err := os.ReadDir(root.Name())
	if err != nil {
		return nil, fmt.Errorf("recording: folder: %w", err)
	}
	for _, entry := range entries {
		named, isCopy := namedIn(entry.Name(), run)
		if !isCopy {
			continue
		}
		one, failure := named.asIn(root, run)
		found, err = append(found, one), errors.Join(err, failure)
	}
	slices.SortFunc(found, oldestFirst)
	return found, err
}

func oldestFirst(
	a copied,
	b copied,
) int {
	return cmp.Compare(a.count, b.count)
}

func (c copied) asIn(
	root *os.Root,
	run string,
) (copied, error) {
	info, err := root.Stat(run + c.suffix)
	if err != nil {
		return c, fmt.Errorf("recording: size: %w", err)
	}
	c.to = c.from + info.Size()
	return c, nil
}
