package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockExtensions struct {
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
}

func (m *MockExtensions) Versions(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	if m.VersionsFn == nil {
		return nil, nil
	}
	return m.VersionsFn(ctx, ns)
}

func (m *MockExtensions) ParentVersions(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	if m.ParentVersionsFn == nil {
		return nil, nil
	}
	return m.ParentVersionsFn(ctx, parent)
}

func (m *MockExtensions) HeldManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	if m.HeldManifestFn == nil {
		return nil, false
	}
	return m.HeldManifestFn(ctx, ns)
}
