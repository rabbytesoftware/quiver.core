package manifestrefresh

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type refreshSwitch = func(
	ctx context.Context,
	ns domain.Namespace,
) (version *domain.Arrow, isSwitching bool, err error)
