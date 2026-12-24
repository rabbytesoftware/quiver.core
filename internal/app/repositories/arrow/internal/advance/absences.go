package advance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Absences interface {
	KnownAbsent(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	) bool
	RecordAbsent(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	)
}
