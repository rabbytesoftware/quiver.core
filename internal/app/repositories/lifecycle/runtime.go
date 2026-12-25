package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/leftover"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/rowremoval"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	bracket.Runtime
	settle.Runtime
	deps.Runtime
	retarget.Runtime
	rowremoval.Runtime
	removal.States
	removal.Stopper
	removal.Uninstaller
	service.Runtime
	jobrunner.Runtime
	leftover.Runtime
	ResumeRecovery(
		ctx context.Context,
	) (hasSettled bool, err error)
	OnRuntimeEnded(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
}
