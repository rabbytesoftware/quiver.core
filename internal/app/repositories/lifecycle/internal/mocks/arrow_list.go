package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type MockArrowList struct {
	ListFn func(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
}

func (m *MockArrowList) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx, userInstalled)
	}
	return nil, nil
}
