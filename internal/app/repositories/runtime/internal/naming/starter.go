package naming

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Starter interface {
	Start(
		ctx context.Context,
		request wizard.RunRequest,
	) wizard.Execution
}
