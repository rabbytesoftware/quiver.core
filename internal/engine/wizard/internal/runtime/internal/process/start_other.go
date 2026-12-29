//go:build darwin || windows

package process

import (
	"context"
	"strconv"
)

func startsOf(
	ctx context.Context,
	pids []int,
) (map[int]string, error) {
	starts := make(map[int]string, len(pids))
	for _, pid := range pids {
		created, err := lookupOf(pid).CreateTimeWithContext(ctx)
		if err != nil {
			continue
		}
		starts[pid] = strconv.FormatInt(created, 10)
	}
	return starts, nil
}

func isSameStart(
	saved string,
	seen string,
) bool {
	return saved != "" && saved == seen
}
