package runtime

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *runtimeRepository) ClearVersionBadge(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := SetVersionOutdated(s.axRuntime)(ctx, ns, false); err != nil {
		return fmt.Errorf("clear version badge: %w", err)
	}
	return nil
}
