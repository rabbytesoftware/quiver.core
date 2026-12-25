package mocks

import "context"

type MockJobMover struct {
	MoveJobFn func(
		ctx context.Context,
		id string,
		position int,
	) error
}

func (m *MockJobMover) MoveJob(
	ctx context.Context,
	id string,
	position int,
) error {
	if m.MoveJobFn != nil {
		return m.MoveJobFn(ctx, id, position)
	}
	return nil
}
