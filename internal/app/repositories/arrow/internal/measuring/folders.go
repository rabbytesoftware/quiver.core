package measuring

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type Folders interface {
	Usage(
		ctx context.Context,
		ns domain.Namespace,
	) (diskusage.Usage, error)
}
