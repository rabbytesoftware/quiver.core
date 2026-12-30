package group

import (
	"context"
	"slices"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

func addressOf(
	pid int,
) int {
	return pid
}

func membersOf(
	_ context.Context,
	leader int32,
) ([]int32, error) {
	return []int32{leader}, nil
}

func anyRuns(
	ctx context.Context,
	_ int32,
	members []int32,
) bool {
	return slices.ContainsFunc(members, func(
		pid int32,
	) bool {
		runs, err := psprocess.PidExistsWithContext(ctx, pid)
		return err == nil && runs
	})
}
