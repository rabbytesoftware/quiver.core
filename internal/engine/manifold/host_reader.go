package manifold

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type HostReader interface {
	ResolveFoundArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error)
	RepoMetadata(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RepoMetadata, error)
}
