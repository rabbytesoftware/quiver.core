package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/rest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	moving.Runtime
	admission.Runtime
	rest.Runtime
	Steps

	EndRuns(
		ctx context.Context,
		jobID string,
	) error
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
