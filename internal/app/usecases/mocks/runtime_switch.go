package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type MockSwitchedRuntime struct {
	OnRuntimeInheritedFn func(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	InheritFn func(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}

func (m *MockSwitchedRuntime) OnRuntimeInherited(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	if m.OnRuntimeInheritedFn == nil {
		return nil
	}
	return m.OnRuntimeInheritedFn(fn)
}

func (m *MockSwitchedRuntime) Inherit(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if m.InheritFn == nil {
		return nil
	}
	return m.InheritFn(ctx, from, to)
}

func (m *MockSwitchedRuntime) EndRuns(
	context.Context,
	string,
) error {
	return nil
}
