package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockSwitchedRuntime struct {
	Inherited []domain.Namespace
}

func (m *MockSwitchedRuntime) RenameOutput(
	context.Context,
	domain.Namespace,
	domain.Namespace,
) error {
	return nil
}

func (m *MockSwitchedRuntime) Inherit(
	_ context.Context,
	_ domain.Namespace,
	to domain.Namespace,
) error {
	m.Inherited = append(m.Inherited, to)
	return nil
}

func (m *MockSwitchedRuntime) EndRuns(
	context.Context,
	string,
) error {
	return nil
}
