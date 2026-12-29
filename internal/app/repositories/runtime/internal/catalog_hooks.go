package runtimeinternal

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type CatalogHooks struct {
	MarkInstalled         func(ctx context.Context, ns domain.Namespace, at time.Time) error
	MarkUninstalled       func(ctx context.Context, ns domain.Namespace) error
	MarkLastUsed          func(ctx context.Context, ns domain.Namespace, at time.Time) error
	ReconcileVersionBadge func(ctx context.Context, ns domain.Namespace) error
	RefreshManifest       func(ctx context.Context, ns domain.Namespace, method string) error
	Reassemble            func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) ([]domainStep.Step, error)
	SurfaceReady func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool
	CloseSurface func(ns domain.Namespace)
	RowSaved     func(ctx context.Context, ns domain.Namespace, row domainRuntime.ArrowRuntime)
}

func (h CatalogHooks) rowSaved(
	ctx context.Context,
	ns domain.Namespace,
	row domainRuntime.ArrowRuntime,
) {
	if h.RowSaved != nil {
		h.RowSaved(ctx, ns, row)
	}
}
