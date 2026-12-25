package reconnection

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

type Core interface {
	Health(
		ctx context.Context,
	) error
	SubscribeDownloads(
		ctx context.Context,
	) (<-chan download.QueueEventDTO, error)
}
