package keepfolder

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Folders interface {
	KeepFolders(
		ctx context.Context,
		rows []domain.Namespace,
	) error
}
