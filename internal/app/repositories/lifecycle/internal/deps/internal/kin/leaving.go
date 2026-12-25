package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Leaving interface {
	AwaitUninstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
