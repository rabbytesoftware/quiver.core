package mocks

import "context"

func (m *MockDownloadQueue) RecordSteps(
	context.Context,
	string,
) error {
	return m.called("record steps")
}
