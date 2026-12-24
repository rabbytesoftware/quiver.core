package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type OutputService struct {
	ReadFn func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.Output, error)
	FollowFn func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.OutputFeed, error)
}

func (m *OutputService) Read(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.Output, error) {
	return m.ReadFn(ctx, ns, method, lines)
}

func (m *OutputService) Follow(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.OutputFeed, error) {
	return m.FollowFn(ctx, ns, method, lines)
}
