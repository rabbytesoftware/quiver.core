package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extensions interface {
	JoinParent(
		ctx context.Context,
		ns domain.Namespace,
	) error
	JoinWithOlder(
		ctx context.Context,
		ns domain.Namespace,
		refusal error,
	) error
	MarkParent(
		ctx context.Context,
		extension domain.Namespace,
	) error
	NeedsParent(
		ctx context.Context,
		parent domain.Namespace,
	) (bool, error)
	RemoveWithParent(
		ctx context.Context,
		parent domain.Namespace,
		mayGo func(ctx context.Context) error,
		leave func(ctx context.Context) error,
	) error
}
