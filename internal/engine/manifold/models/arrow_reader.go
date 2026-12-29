package models

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ArrowReader interface {
	ResolveArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error)

	ResolveArrowAtCommit(
		ctx context.Context,
		ns domain.Namespace,
		ref string,
		commit string,
	) (*domain.Arrow, []byte, string, error)

	ParseArrow(
		data []byte,
	) (*domain.Arrow, error)
}
