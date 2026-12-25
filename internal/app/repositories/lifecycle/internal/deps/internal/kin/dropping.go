package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping interface {
	Drop(
		ctx context.Context,
		declared []domain.Namespace,
	) error
}
