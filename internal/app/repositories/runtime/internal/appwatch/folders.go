package appwatch

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type folders interface {
	FindWorkDir(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error)
}
