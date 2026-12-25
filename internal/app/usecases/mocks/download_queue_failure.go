package mocks

import "context"

func (m *MockDownloadQueue) RecordFailure(
	context.Context,
	string,
	error,
) error {
	return m.called("record failure")
}
