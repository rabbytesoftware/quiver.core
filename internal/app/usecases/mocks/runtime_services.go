package mocks

import "context"

func (m *MockRuntime) StopRenewal(
	ctx context.Context,
) error {
	if m.StopRenewalFn != nil {
		return m.StopRenewalFn(ctx)
	}
	return nil
}
