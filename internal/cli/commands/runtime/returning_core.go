package runtime

import (
	"context"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

type returningCore interface {
	Health(
		ctx context.Context,
	) error
	SubscribeDownloads(
		ctx context.Context,
	) (<-chan download.QueueEventDTO, error)
	GetArrow(
		ctx context.Context,
		ns string,
	) (apidto.ArrowDetailDTO, error)
}
