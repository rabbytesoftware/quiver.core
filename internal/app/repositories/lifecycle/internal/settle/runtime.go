package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
