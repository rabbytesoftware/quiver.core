package start

import (
	"context"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

func Of(
	ctx context.Context,
	pids []int32,
) (map[int32]string, error) {
	mark, err := markOfThisBoot(ctx)
	if err != nil {
		return nil, err
	}

	starts := make(map[int32]string, len(pids))
	for _, pid := range pids {
		created, err := (&psprocess.Process{Pid: pid}).CreateTimeWithContext(ctx)
		if err != nil {
			continue
		}
		starts[pid] = mark(created)
	}
	return starts, nil
}

func IsSame(
	saved string,
	seen string,
) bool {
	return isSame(saved, seen)
}
