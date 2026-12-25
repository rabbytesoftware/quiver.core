package retirement

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type WithdrawFn func(
	ctx context.Context,
	ns domain.Namespace,
) error
