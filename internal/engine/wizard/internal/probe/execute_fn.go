package probe

import (
	"context"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

type ExecuteFn func(
	ctx context.Context,
	req models.RunRequest,
	s domainstep.Step,
	emit func(models.Event),
) error
