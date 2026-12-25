package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockReleases struct {
	NewestAcceptedFn func(
		ctx context.Context,
		identity domain.Namespace,
		kind domain.SelectorKind,
		check func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
	) (*domain.Arrow, error)
	NewerAcceptedFn func(
		ctx context.Context,
		current domain.Arrow,
		ahead domain.Available,
		check func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
	) (*domain.Arrow, error)
	CacheReleaseFn func(
		ctx context.Context,
		identity domain.Namespace,
		release domain.Available,
	) error
}

func (m *MockReleases) NewestAccepted(
	ctx context.Context,
	identity domain.Namespace,
	kind domain.SelectorKind,
	check func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error),
) (*domain.Arrow, error) {
	if m.NewestAcceptedFn == nil {
		return nil, nil
	}
	return m.NewestAcceptedFn(ctx, identity, kind, check)
}

func (m *MockReleases) NewerAccepted(
	ctx context.Context,
	current domain.Arrow,
	ahead domain.Available,
	check func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error),
) (*domain.Arrow, error) {
	if m.NewerAcceptedFn == nil {
		return nil, nil
	}
	return m.NewerAcceptedFn(ctx, current, ahead, check)
}

func (m *MockReleases) CacheRelease(
	ctx context.Context,
	identity domain.Namespace,
	release domain.Available,
) error {
	if m.CacheReleaseFn == nil {
		return nil
	}
	return m.CacheReleaseFn(ctx, identity, release)
}
