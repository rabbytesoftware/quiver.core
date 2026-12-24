package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	State

	RenameOutput(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	Inherit(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}
