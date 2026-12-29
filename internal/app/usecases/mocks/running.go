package mocks

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type MockRunning struct {
	OnSideChangedFn func(fn func(ctx context.Context, rt domainRuntime.ArrowRuntime)) error
	LookForAppsFn   func(
		ctx context.Context,
	)
	StopWatchingAppsFn func(
		ctx context.Context,
	)
}

func (m *MockRunning) OnSideChanged(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	if m.OnSideChangedFn != nil {
		return m.OnSideChangedFn(fn)
	}
	return nil
}

func (m *MockRunning) WatchApps(
	_ context.Context,
) {
}

func (m *MockRunning) StopWatchingApps(
	ctx context.Context,
) {
	if m.StopWatchingAppsFn != nil {
		m.StopWatchingAppsFn(ctx)
	}
}

func (m *MockRunning) LookForApps(
	ctx context.Context,
) {
	if m.LookForAppsFn != nil {
		m.LookForAppsFn(ctx)
	}
}
