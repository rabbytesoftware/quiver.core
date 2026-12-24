package stopping

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

type Recognise func(
	ctx context.Context,
	request models.RecogniseRequest,
) (domainRuntime.Process, models.Recognition)
