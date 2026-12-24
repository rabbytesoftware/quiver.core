package runtimeinternal

import (
	"context"
	"time"

	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type attacher interface {
	ender
	Attach(
		ctx context.Context,
		pid int,
		startedAt time.Time,
	) wizardPkg.Execution
}
