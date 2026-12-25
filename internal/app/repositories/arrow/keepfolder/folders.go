package keepfolder

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Folders interface {
	KeepFolders(
		ctx context.Context,
		used []domain.Namespace,
		unknown []domain.Namespace,
	) error
	FinishRemovals(
		ctx context.Context,
		catalog []domain.Namespace,
	) error
}
