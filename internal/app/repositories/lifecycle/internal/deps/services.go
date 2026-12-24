package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Services interface {
	RunWithServices(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	StopUnneeded(
		ctx context.Context,
	)
	ServicesOf(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
