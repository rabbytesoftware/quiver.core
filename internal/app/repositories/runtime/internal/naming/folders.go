package naming

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Folders interface {
	WorkDirPath(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error)
}
