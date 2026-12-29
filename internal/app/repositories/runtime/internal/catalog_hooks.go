package runtimeinternal

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

// CatalogHooks are the arrow-repository calls the runtime makes as an execution
// ends. They are handed over as closures rather than reached through the arrow
// repository directly because runtime.New itself is constructed with the arrow
// repository's own functions — neither repository can be built first.
//
// Every one of them runs on the drain goroutine (see onBegun), which belongs to
// no asynx worker pool. That is what makes it safe for them to block on the
// arrow aggregate: the cross-instance circular wait documented on
// internal/app/container.go's newAsynx needs an asynx worker blocked on a send
// into another instance, and this deliberately is not one.
type CatalogHooks struct {
	MarkInstalled   func(ctx context.Context, ns domain.Namespace, at time.Time) error
	MarkUninstalled func(ctx context.Context, ns domain.Namespace) error
	MarkLastUsed    func(ctx context.Context, ns domain.Namespace, at time.Time) error
	// ReconcileVersionBadge re-derives the runtime state the badge is read
	// from out of the catalog fact it projects. See reconcileVersionBadge.
	ReconcileVersionBadge func(ctx context.Context, ns domain.Namespace) error
	// RefreshManifest resolves the manifest again from its host, at the release
	// method is running, and stages the result on the arrow.
	RefreshManifest func(ctx context.Context, ns domain.Namespace, method string) error
	// Reassemble rebuilds a method's steps from the arrow as it now stands.
	Reassemble func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) ([]domainStep.Step, error)
	// SurfaceReady reports whether the surface answers requests. Called by
	// the readiness probe until it does.
	SurfaceReady func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool
	// CloseSurface releases what a finished execution's surface held (its
	// socket file).
	CloseSurface func(ns domain.Namespace)
	Drains       shutdown.Group
}
