package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockReleases struct {
	NewestAcceptedFn func(
		ctx context.Context,
		identity domain.Namespace,
		kind domain.SelectorKind,
		check store.AcceptFunc,
	) (*domain.Arrow, error)
	NewerAcceptedFn func(
		ctx context.Context,
		current domain.Arrow,
		ahead domain.Available,
		check store.AcceptFunc,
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
	check store.AcceptFunc,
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
	check store.AcceptFunc,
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
