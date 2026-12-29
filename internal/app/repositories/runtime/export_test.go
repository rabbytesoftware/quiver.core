package runtime

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"

	"github.com/char2cs/asynx"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

// Re-export for tests.
type ResolvedExecution = assembler.ResolvedExecution

// NewTestable creates a Runtime with an injected Assembler, for unit testing.
// The badge reconcile is variadic so the tests that predate it — every test
// that does not care what an execution's end does to the outdated badge — read
// the same as they always did.
func NewTestable(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	asm assembler.Assembler,
	markInstalled MarkInstalledFn,
	markUninstalled MarkUninstalledFn,
	markLastUsed MarkLastUsedFn,
	hasDependents HasDependentsFn,
	listArrows ListArrowsFn,
	listRuntimeAggregates ListRuntimeAggregatesFn,
	reconcileVersionBadge ...func(ctx context.Context, ns domain.Namespace) error,
) (Runtime, error) {
	repo := &runtimeRepository{
		Hooks:                 runtimeinternal.NewHooks(axRuntime),
		axRuntime:             axRuntime,
		wizard:                w,
		hasDependents:         hasDependents,
		listArrows:            listArrows,
		listRuntimeAggregates: listRuntimeAggregates,
		drains:                shutdown.NewGroup(),
	}
	repo.Launch = launch.New(axRuntime, asm, repo.GetRuntime)
	repo.reactions = runtimeinternal.CatalogHooks{
		MarkInstalled:   markInstalled,
		MarkUninstalled: markUninstalled,
		MarkLastUsed:    markLastUsed,
		Drains:          repo.drains,
	}
	if len(reconcileVersionBadge) > 0 {
		repo.reactions.ReconcileVersionBadge = reconcileVersionBadge[0]
		repo.reconcileBadge = reconcileVersionBadge[0]
	}

	repo.recovery = runtimeinternal.NewRecovery(axRuntime, w, repo.reactions)
	if err := repo.react(); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
}

// SurfaceHooks exposes the surface hooks withSurface adds to the drain's.
func SurfaceHooks(
	surfaces surface.Surface,
) (
	ready func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool,
	closeSurface func(ns domain.Namespace),
) {
	hooks := withSurface(runtimeinternal.CatalogHooks{}, surfaces)
	return hooks.SurfaceReady, hooks.CloseSurface
}

// WithNetbridge hands a test repository the Netbridge New would have been given.
func WithNetbridge(rt Runtime, nb netbridge.Netbridge) Runtime {
	rt.(*runtimeRepository).netbridge = nb
	return rt
}
