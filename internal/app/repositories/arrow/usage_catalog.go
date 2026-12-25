package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type UsageCatalog interface {
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
