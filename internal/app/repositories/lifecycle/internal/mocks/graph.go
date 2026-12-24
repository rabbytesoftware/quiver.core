package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockGraph struct {
	MockGraphExtensions

	ResolveFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	HasDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
	GetDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	DiffDepsFn func(
		old *domain.Arrow,
		new *domain.Arrow,
	) models.DepDiff
	ServicesFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	ServiceDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

func (m *MockGraph) Services(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ServicesFn != nil {
		return m.ServicesFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) ServiceDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ServiceDependentsFn != nil {
		return m.ServiceDependentsFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	if m.ResolveFn != nil {
		return m.ResolveFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) HasDependents(
	ctx context.Context,
	ns domain.Namespace,
	excludeNs domain.Namespace,
) (bool, error) {
	if m.HasDependentsFn != nil {
		return m.HasDependentsFn(ctx, ns, excludeNs)
	}
	return false, nil
}

func (m *MockGraph) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.GetDependentsFn != nil {
		return m.GetDependentsFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) DiffDeps(
	old *domain.Arrow,
	new *domain.Arrow,
) models.DepDiff {
	if m.DiffDepsFn != nil {
		return m.DiffDepsFn(old, new)
	}
	return models.DepDiff{}
}
