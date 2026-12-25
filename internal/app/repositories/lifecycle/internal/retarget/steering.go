package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Steering interface {
	Cancel(
		jobID string,
	) (isCancelled bool)
	LetGo(
		jobID string,
	)
	RefreshVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (version *domain.Arrow, isSwitching bool, err error)
	TakeEnd(
		run domainRuntime.ArrowRuntime,
	) (isOwn bool)
}
