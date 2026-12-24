package runtime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/appwatch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/methodlist"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/openport"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/prefetch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/printout"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/servicerun"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/siderun"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/stopping"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Runtime interface {
	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	Fetch(
		ctx context.Context,
		order domainRuntime.RunOrder,
		report func(progress downloadjob.Progress),
	) error
	FetchSize(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (downloadjob.Size, error)
	appwatch.AppWatch
	printout.Output
	BeginInstall(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	CheckExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	BeginService(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginStop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	BeginUpdate(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error

	RuntimeExists(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)

	Start(
		ctx context.Context,
		endedLate func(
			ctx context.Context,
		),
	)
	Shutdown(
		ctx context.Context,
	) error

	OnRuntimeEnded(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeEndedDurable(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeBegun(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeRecovered(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeDetached(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimePIDRecorded(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeSurfaceSet(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeOutdated(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeOutdatedCleared(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeStepAdvanced(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimePreinstalled(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeInherited(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnSideChanged(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	ListenEnded(
		ctx context.Context,
		ns domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error)
	AwaitStopped(
		ctx context.Context,
		ns domain.Namespace,
	) error
	SettlePorts(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkOutdated(
		ctx context.Context,
		ns domain.Namespace,
		addedDeps []domain.Namespace,
		removedDeps []domain.Namespace,
	) error
	SettleDepSync(
		ctx context.Context,
		ns domain.Namespace,
		pending domainRuntime.DepSyncInfo,
	) error
	ClearVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkReady(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Inherit(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Methods(
		arrow domain.Arrow,
	) []domain.MethodEntry
	ServiceRuns(
		ctx context.Context,
	) ([]domain.Namespace, error)
	StopRenewal(
		ctx context.Context,
	) error
}

type runtimeRepository struct {
	launch.Launch
	prefetch.Prefetch
	runtimeinternal.Hooks
	appwatch.AppWatch
	printout.Output

	axRuntime             asynx.Asynx[domainRuntime.ArrowRuntime]
	reconcileBadge        func(ctx context.Context, ns domain.Namespace) error
	wizard                wizardPkg.Wizard
	listArrows            ListArrowsFn
	listRuntimeAggregates ListRuntimeAggregatesFn
	drains                shutdown.Group
	printout              printout.Printout
	reactions             runtimeinternal.CatalogHooks
	nb                    Ports
	exposure              exposure.Exposure
	opens                 func(
		arrow domain.Arrow,
		target domain.Target,
		method string,
	) []string
	os       domain.OS
	stopping stopping.Stopping
}

func New(
	getArrow GetArrowFn,
	getDepArrow GetArrowFn,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	surfaces surface.Surface,
	nb Ports,
	v vault.Vault,
	markInstalled MarkInstalledFn,
	markUninstalled MarkUninstalledFn,
	markLastUsed MarkLastUsedFn,
	listArrows ListArrowsFn,
	os domain.OS,
	listRuntimeAggregates ListRuntimeAggregatesFn,
	refreshManifest RefreshManifestFn,
	transcript transcript.Transcript,
	appWatchInterval *time.Duration,
) (Runtime, error) {
	opens := openport.NoPorts
	if nb.Forwards() {
		opens = openport.OpenPorts
	}
	planned := assembler.NewPlanned(
		assembler.New(assembler.GetArrowFn(getArrow), assembler.GetArrowFn(getDepArrow), axRuntime, v, nb, surfaces, os),
		assembler.GetArrowFn(getArrow),
		opens,
		os,
	)
	surfaceReady, closeSurface := assembler.SurfaceHooks(surfaces)
	repo := &runtimeRepository{
		Hooks:                 runtimeinternal.NewHooks(axRuntime),
		axRuntime:             axRuntime,
		wizard:                w,
		nb:                    nb,
		opens:                 opens,
		os:                    os,
		listArrows:            listArrows,
		listRuntimeAggregates: listRuntimeAggregates,
		reconcileBadge:        ReconcileVersionBadge(getArrow, axRuntime),
		drains:                shutdown.NewGroup(),
		AppWatch: appwatch.New(
			axRuntime, w, v, listArrows, os, appwatch.Every(appwatch.Interval(appWatchInterval)),
		),
	}
	repo.exposure = exposure.New(nb, repo.GetRuntime)
	repo.stopping = stopping.New(repo.GetState)
	repo.Launch = launch.New(axRuntime, planned, repo.GetRuntime)
	repo.Prefetch = prefetch.New(planned, w)
	repo.printout = printout.New(transcript)
	repo.Output = repo.printout
	repo.reactions = runtimeinternal.CatalogHooks{
		MarkInstalled:         markInstalled,
		MarkUninstalled:       markUninstalled,
		MarkLastUsed:          markLastUsed,
		ReconcileVersionBadge: repo.reconcileBadge,
		RefreshManifest:       refreshManifest,
		Reassemble:            repo.Reassemble,
		SurfaceReady:          surfaceReady,
		CloseSurface:          closeSurface,
		Printout:              repo.printout,
		Drains:                repo.drains,
		FollowPorts:           repo.exposure.Follow,
		StateChanged:          repo.stopping.Changed,
	}

	if err := repo.react(); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
}

func (s *runtimeRepository) react() error {
	return errors.Join(
		runtimeinternal.RegisterReactions(s.axRuntime, s.reactions, s.wizard),
		siderun.SideRun(s.axRuntime, s.wizard, s.printout, s.drains, s.exposure.Follow),
	)
}

func (s *runtimeRepository) RuntimeExists(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	_, err := s.axRuntime.Get(ctx, ns.String())
	if err != nil {
		if errors.Is(err, asynxModels.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *runtimeRepository) Start(
	ctx context.Context,
	endedLate func(
		ctx context.Context,
	),
) {
	runtimeinternal.RecoverTransients(ctx, s.listArrows, s.listRuntimeAggregates, s.axRuntime, s.wizard,
		runtimeinternal.WithHooks(s.reactions), runtimeinternal.WithLateEnds(endedLate))
	s.exposure.StartRenewal(ctx)
}

func (s *runtimeRepository) Shutdown(
	ctx context.Context,
) error {
	return shutdown.Split(ctx, "runtime shutdown", []shutdown.Phase{
		{Name: "wizard", Run: s.shutdownWizard},
		{Name: "drain", Run: s.drains.Stop},
		{Name: "ports", Run: s.exposure.Stop},
		{Name: "aggregate", Run: s.axRuntime.Shutdown},
	})
}

func (s *runtimeRepository) shutdownWizard(ctx context.Context) error {
	if s.wizard == nil {
		return nil
	}
	return s.wizard.Shutdown(ctx)
}

func (s *runtimeRepository) GetState(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	got, err := s.axRuntime.Get(ctx, ns.String())
	if err != nil {
		if errors.Is(err, asynxModels.ErrNotFound) {
			return domain.ArrowStateAbsent, nil
		}
		return "", err
	}
	return got.State, nil
}

func (s *runtimeRepository) GetRuntime(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	got, err := s.axRuntime.Get(ctx, ns.String())
	if err != nil {
		if errors.Is(err, asynxModels.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &got, nil
}

func (s *runtimeRepository) ListenEnded(
	ctx context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	ch, unsub, err := s.axRuntime.Listen("runtime.ended."+ns.String(), 1)
	if err != nil {
		return nil, nil, err
	}
	resultCh := make(chan domainRuntime.ArrowRuntime, 1)
	go func() {
		if evt, ok := <-ch; ok {
			resultCh <- evt.Aggregate
		}
	}()
	return resultCh, unsub, nil
}

func (s *runtimeRepository) AwaitStopped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return s.stopping.Await(ctx, ns)
}

func (s *runtimeRepository) SettlePorts(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return s.exposure.Settle(ctx, ns)
}

func (s *runtimeRepository) MarkOutdated(
	ctx context.Context,
	ns domain.Namespace,
	addedDeps []domain.Namespace,
	removedDeps []domain.Namespace,
) error {
	_, err := s.axRuntime.Send(ctx, runtimecmds.MarkOutdated{
		Namespace:   ns,
		AddedDeps:   addedDeps,
		RemovedDeps: removedDeps,
	})
	if err != nil {
		if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
			return apperrors.ErrStateViolation
		}
		return err
	}
	return nil
}

func (s *runtimeRepository) ClearVersionBadge(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := SetVersionOutdated(s.axRuntime)(ctx, ns, false); err != nil {
		return fmt.Errorf("clear version badge: %w", err)
	}
	return nil
}

func (s *runtimeRepository) ReconcileVersionBadge(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := s.reconcileBadge(ctx, ns); err != nil {
		return fmt.Errorf("reconcile version badge: %w", err)
	}
	return nil
}

// MarkReady sends the same RecordPreinstalled command MarkPreinstalled sends,
// as a plain method rather than a construction-time closure: its caller holds
// a Runtime built by New, so none of MarkPreinstalled's construction-order
// constraint applies here.
func (s *runtimeRepository) MarkReady(ctx context.Context, ns domain.Namespace) error {
	_, err := s.axRuntime.SendWait(ctx, runtimecmds.RecordPreinstalled{Namespace: ns})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("mark ready %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("mark ready %s: %w", ns, err)
}

func (s *runtimeRepository) Methods(
	arrow domain.Arrow,
) []domain.MethodEntry {
	return methodlist.MethodList(arrow, s.os, s.opens)
}

func (s *runtimeRepository) ServiceRuns(
	ctx context.Context,
) ([]domain.Namespace, error) {
	return servicerun.ServiceRuns(ctx, s.listRuntimeAggregates, s.GetRuntime)
}

func (s *runtimeRepository) StopRenewal(
	ctx context.Context,
) error {
	return s.exposure.StopRenewal(ctx)
}
