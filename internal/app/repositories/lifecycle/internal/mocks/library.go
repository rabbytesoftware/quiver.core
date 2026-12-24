package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type MockLibrary struct {
	ListFn func(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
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
