package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *runtimeRepository) AwaitUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return s.stopping.AwaitUninstall(ctx, ns)
}
