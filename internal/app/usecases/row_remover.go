package usecases

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type RowRemover interface {
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
