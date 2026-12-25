package runtime

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/heritage"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobend"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/rest"

	"context"
	"fmt"

	"github.com/char2cs/asynx"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobrun"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/openport"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/printout"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/stopping"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func NewTestable(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	asm assembler.Assembler,
	markInstalled MarkInstalledFn,
	markUninstalled MarkUninstalledFn,
	markLastUsed MarkLastUsedFn,
	listArrows ListArrowsFn,
	listRuntimeAggregates ListRuntimeAggregatesFn,
	reconcileVersionBadge ...func(ctx context.Context, ns domain.Namespace) error,
) (Runtime, error) {
	repo := &runtimeRepository{
		Hooks:                 runtimeinternal.NewHooks(axRuntime),
		axRuntime:             axRuntime,
		wizard:                w,
		listArrows:            listArrows,
		listRuntimeAggregates: listRuntimeAggregates,
		drains:                shutdown.NewGroup(),
		nb:                    &mocks.Netbridge{Closed: true},
		opens:                 openport.NoPorts,
		os:                    domain.CurrentOS(),
	}
	repo.exposure = exposure.New(repo.nb, repo.GetRuntime)
	repo.stopping = stopping.New(repo.GetState)
	repo.JobEnd = jobend.New(jobrun.New().End, listRuntimeAggregates, repo.GetRuntime, repo.stopping.Until)
	repo.Rest = rest.New(repo.GetRuntime, repo.stopping.Until)
	repo.Heritage = heritage.New(axRuntime, repo.GetRuntime, repo.Forget)
	repo.Launch = launch.New(axRuntime, asm, repo.GetRuntime)
	repo.printout = printout.New(&mocks.Transcript{})
	repo.Output = repo.printout

	repo.reactions = runtimeinternal.CatalogHooks{
		MarkInstalled:   markInstalled,
		MarkUninstalled: markUninstalled,
		MarkLastUsed:    markLastUsed,
		Drains:          repo.drains,
		FollowPorts:     repo.exposure.Follow,
		StateChanged:    repo.stopping.Changed,
	}
	if len(reconcileVersionBadge) > 0 {
		repo.reactions.ReconcileVersionBadge = reconcileVersionBadge[0]
		repo.reconcileBadge = reconcileVersionBadge[0]
	}

	repo.recovery = runtimeinternal.NewRecovery(axRuntime, w, repo.reactions)
	repo.reactions.PutOff = repo.recovery.PutOff
	if err := repo.react(); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
}

func WithPorts(
	rt Runtime,
	nb Ports,
) Runtime {
	rt.(*runtimeRepository).nb = nb
	return rt
}

func WithTranscript(
	rt Runtime,
	kept transcript.Transcript,
) Runtime {
	repo := rt.(*runtimeRepository)
	repo.printout = printout.New(kept)
	repo.Output = repo.printout
	return repo
}
