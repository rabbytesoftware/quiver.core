package siderun

import (
	"context"

	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type starter interface {
	Start(
		ctx context.Context,
		req wizardPkg.RunRequest,
	) wizardPkg.Execution
}
