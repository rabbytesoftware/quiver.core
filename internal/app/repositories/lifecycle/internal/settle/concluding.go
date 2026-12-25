package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Concluding interface {
	Outcome(
		ns domain.Namespace,
	) (<-chan error, func())
	Record(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
	RestoreInterrupted(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
