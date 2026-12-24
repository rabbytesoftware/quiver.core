package appwatch

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Leaving interface {
	LeaveApps(
		ctx context.Context,
		names ...domain.Namespace,
	) (letBack func())
}
