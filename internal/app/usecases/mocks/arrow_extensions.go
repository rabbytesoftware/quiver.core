package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockArrowExtensions struct {
	MockArrowDrops

	VersionsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	ParentVersionsFn func(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	HeldManifestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool)
	RequireAcceptedFn func(
		ctx context.Context,
		ns domain.Namespace,
		version *domain.Arrow,
	) error
	NewestAcceptedFn func(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (*domain.Arrow, error)
}

func (m *MockArrowExtensions) Versions(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	if m.VersionsFn == nil {
		return nil, nil
	}
	return m.VersionsFn(ctx, ns)
}

func (m *MockArrowExtensions) ParentVersions(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	if m.ParentVersionsFn == nil {
		return nil, nil
	}
	return m.ParentVersionsFn(ctx, parent)
}

func (m *MockArrowExtensions) HeldManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	if m.HeldManifestFn == nil {
		return nil, false
	}
	return m.HeldManifestFn(ctx, ns)
}

func (m *MockArrowExtensions) NewestAccepted(
	ctx context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (*domain.Arrow, error) {
	if m.NewestAcceptedFn == nil {
		return nil, nil
	}
	return m.NewestAcceptedFn(ctx, ns, accepts)
}

func (m *MockArrowExtensions) RequireAccepted(
	ctx context.Context,
	ns domain.Namespace,
	version *domain.Arrow,
) error {
	if m.RequireAcceptedFn == nil {
		return nil
	}
	return m.RequireAcceptedFn(ctx, ns, version)
}
