package extension_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type kept map[domain.Namespace]*domain.Arrow

func (k kept) HeldManifest(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	arrow, held := k[ns]
	return arrow, held
}
