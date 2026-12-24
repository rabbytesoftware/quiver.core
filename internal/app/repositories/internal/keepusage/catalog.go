package keepusage

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Catalog interface {
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
