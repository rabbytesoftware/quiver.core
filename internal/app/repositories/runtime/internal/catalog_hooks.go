package runtimeinternal

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobrun"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type CatalogHooks struct {
	MarkInstalled         func(ctx context.Context, ns domain.Namespace, at time.Time) error
	MarkUninstalled       func(ctx context.Context, ns domain.Namespace) error
	MarkLastUsed          func(ctx context.Context, ns domain.Namespace, at time.Time) error
	ReconcileVersionBadge func(ctx context.Context, ns domain.Namespace) error
	RefreshManifest       func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
	) (*domain.Arrow, error)
	Reassemble func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
		manifest *domain.Arrow,
	) ([]domainStep.Step, error)
	Runs         jobrun.JobRuns
	SurfaceReady func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool
	CloseSurface func(ns domain.Namespace)
	Printout     Printout
	Drains       shutdown.Group
	FollowPorts  func(ctx context.Context, ns domain.Namespace)
	StateChanged func(ns domain.Namespace)
	Placement    placement.Placement
	PutOff       func(
		ctx context.Context,
		ns domain.Namespace,
		err error,
		again func(
			ctx context.Context,
		),
	)
}

func (h CatalogHooks) portsMayChange(
	ctx context.Context,
	ns domain.Namespace,
) {
	if h.FollowPorts != nil {
		h.FollowPorts(ctx, ns)
	}
}

func (h CatalogHooks) stateChanged(
	ns domain.Namespace,
) {
	if h.StateChanged != nil {
		h.StateChanged(ns)
	}
}

func (h CatalogHooks) begin(
	ctx context.Context,
	jobID string,
) (run context.Context, over func()) {
	if h.Runs == nil {
		return ctx, func() {}
	}
	return h.Runs.Begin(ctx, jobID)
}
