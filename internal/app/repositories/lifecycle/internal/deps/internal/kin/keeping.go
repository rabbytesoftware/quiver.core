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
	NeedsParent(
		ctx context.Context,
		parent domain.Namespace,
	) (bool, error)
}
