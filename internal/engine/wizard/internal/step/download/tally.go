package download

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type tally struct {
	received []int64
	totals   []*int64
}

func newTally(
	files []aheadFile,
) *tally {
	counted := &tally{received: make([]int64, len(files)), totals: make([]*int64, len(files))}
	for i, file := range files {
		counted.received[i], counted.totals[i] = file.held.received()
	}
	return counted
}

func (t *tally) reporting(
	i int,
	report func(progress downloadjob.Progress),
) func(received int64, total *int64) {
	return func(received int64, total *int64) {
		t.received[i] = received
		t.totals[i] = total
		report(t.progress())
	}
}

func (t *tally) progress() downloadjob.Progress {
	return downloadjob.Progress{Files: len(t.received), Received: sum(t.received), Total: sumKnown(t.totals)}
}

func sum(
	counts []int64,
) int64 {
	total := int64(0)
	for _, count := range counts {
		total += count
	}
	return total
}

func sumKnown(
	sizes []*int64,
) *int64 {
	if slices.Contains(sizes, nil) {
		return nil
	}
	total := int64(0)
	for _, size := range sizes {
		total += *size
	}
	return &total
}
