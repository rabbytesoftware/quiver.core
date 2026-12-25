package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	MarkParent(
		ctx context.Context,
		extension domain.Namespace,
	) error
	IsWanted(
		ctx context.Context,
		arrow domain.Arrow,
	) (bool, error)
}
