package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Drops interface {
	Arm()
	Restore(
		ctx context.Context,
		replaced domain.Arrow,
		installed manifest.Fetched,
	) error
}
