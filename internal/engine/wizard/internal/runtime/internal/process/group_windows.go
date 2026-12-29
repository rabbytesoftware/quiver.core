package process

import (
	"context"
	"slices"
)

func membersOf(
	_ context.Context,
	leader int,
) ([]int, error) {
	return []int{leader}, nil
}

func anyRuns(
	_ context.Context,
	_ int,
	members []int,
) bool {
	return slices.ContainsFunc(members, isAlive)
}
