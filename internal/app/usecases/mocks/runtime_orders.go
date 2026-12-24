package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type MockRuntimeOrders struct {
	PrepareFn      func(ctx context.Context, order domainRuntime.RunOrder) error
	BeginInstallFn func(ctx context.Context, order domainRuntime.RunOrder) error
	BeginUpdateFn  func(ctx context.Context, order domainRuntime.RunOrder) error
}

func (m *MockRuntimeOrders) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return give(ctx, order, m.PrepareFn)
}

func (m *MockRuntimeOrders) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return give(ctx, order, m.BeginInstallFn)
}

func (m *MockRuntimeOrders) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return give(ctx, order, m.BeginUpdateFn)
}

func (m *MockRuntimeOrders) Fetch(
	context.Context,
	domainRuntime.RunOrder,
	func(progress downloadjob.Progress),
) error {
	return nil
}

func (m *MockRuntimeOrders) FetchSize(
	context.Context,
	domainRuntime.RunOrder,
) (downloadjob.Size, error) {
	return downloadjob.Size{}, nil
}

func give(
	ctx context.Context,
	order domainRuntime.RunOrder,
	to func(ctx context.Context, order domainRuntime.RunOrder) error,
) error {
	if to == nil {
		return nil
	}
	return to(ctx, order)
}
