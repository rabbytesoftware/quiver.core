package keepusage

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type Catalog interface {
	MeasureUsage(
		ctx context.Context,
		ns domain.Namespace,
	) (diskusage.Usage, error)
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
		usage diskusage.Usage,
	) error
}
