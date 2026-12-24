package runtimeinternal

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type attacher interface {
	Attach(
		ctx context.Context,
		process domainRuntime.ProcessID,
	) wizardPkg.Execution
}
