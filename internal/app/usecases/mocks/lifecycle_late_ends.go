package mocks

import "context"

type MockLifecycleLateEnds struct {
	OnEndedLateFn func(
		ctx context.Context,
	)
}

func (m *MockLifecycleLateEnds) OnEndedLate(
	ctx context.Context,
) {
	if m.OnEndedLateFn != nil {
		m.OnEndedLateFn(ctx)
	}
}
