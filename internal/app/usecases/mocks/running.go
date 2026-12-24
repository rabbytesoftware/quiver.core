package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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
	ReadOutputFn func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.Output, error)
	FollowOutputFn func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.OutputFeed, error)
	RenameOutputFn func(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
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

func (m *MockRunning) ReadOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.Output, error) {
	if m.ReadOutputFn != nil {
		return m.ReadOutputFn(ctx, ns, method, lines)
	}
	return models.Output{}, nil
}

func (m *MockRunning) FollowOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.OutputFeed, error) {
	if m.FollowOutputFn != nil {
		return m.FollowOutputFn(ctx, ns, method, lines)
	}
	return models.OutputFeed{}, nil
}

func (m *MockRunning) RenameOutput(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if m.RenameOutputFn != nil {
		return m.RenameOutputFn(ctx, from, to)
	}
	return nil
}
