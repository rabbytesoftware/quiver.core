package runtime

import (
	"context"
	"fmt"

	"github.com/char2cs/asynx"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/draining"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/openports"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

// Re-export for tests.
type ResolvedExecution = assembler.ResolvedExecution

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
		draining:              draining.New(),
		ports:                 noPorts{},
		opens:                 openports.NoPorts,
		os:                    domain.CurrentOS(),
	}
	repo.exposure = exposure.New(repo.ports, repo.GetRuntime)
	repo.Launch = launch.New(axRuntime, asm, repo.GetState)

	hooks := runtimeinternal.CatalogHooks{
		MarkInstalled:   markInstalled,
		MarkUninstalled: markUninstalled,
		MarkLastUsed:    markLastUsed,
	}
	if len(reconcileVersionBadge) > 0 {
		hooks.ReconcileVersionBadge = reconcileVersionBadge[0]
		repo.reconcileBadge = reconcileVersionBadge[0]
	}

	if err := runtimeinternal.RegisterReactions(
		axRuntime, hooks, w, repo.draining.Add,
	); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
}

func WithPorts(
	rt Runtime,
	ports Ports,
) Runtime {
	rt.(*runtimeRepository).ports = ports
	return rt
}
