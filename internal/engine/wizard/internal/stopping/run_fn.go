package stopping

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

type RunFn func(
	ctx context.Context,
	req models.RunRequest,
	target models.Target,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome
