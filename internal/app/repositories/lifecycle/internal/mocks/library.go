package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockLibrary struct {
	ListFn func(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	MarkDroppedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkNeededFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockLibrary) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	if m.ListFn == nil {
		return nil, nil
	}
	return m.ListFn(ctx, userInstalled)
}

func (m *MockLibrary) MarkDropped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.MarkDroppedFn == nil {
		return nil
	}
	return m.MarkDroppedFn(ctx, ns)
}

func (m *MockLibrary) MarkNeeded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.MarkNeededFn == nil {
		return nil
	}
	return m.MarkNeededFn(ctx, ns)
}
