package group

import "context"

func AddressOf(
	pid int,
) int {
	return addressOf(pid)
}

func MembersOf(
	ctx context.Context,
	leader int32,
) ([]int32, error) {
	return membersOf(ctx, leader)
}

func AnyRuns(
	ctx context.Context,
	leader int32,
	members []int32,
) bool {
	return anyRuns(ctx, leader, members)
}
