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
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/ended"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/heritage"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobend"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobrun"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/methodlist"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/openport"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/prefetch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/printout"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/remnant"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/rest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/runlist"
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
	heritage.Heritage
	heritage.Inheriting
	jobend.JobEnd
	rest.Rest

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
	runlist.RunList
	remnant.Remnant
	Resumed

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
		takenAway func(
			ctx context.Context,
			ns domain.Namespace,
		) error,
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
	AwaitUninstalled(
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
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Methods(
		arrow domain.Arrow,
	) []domain.MethodEntry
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
	runlist.RunList
	remnant.Remnant
	heritage.Heritage
	jobend.JobEnd
	rest.Rest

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
	recovery runtimeinternal.Recovery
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
	parentOf ParentOfFn,
	listArrows ListArrowsFn,
	os domain.OS,
	listRuntimeAggregates ListRuntimeAggregatesFn,
	refreshManifest RefreshManifestFn,
	transcript transcript.Transcript,
	appWatchInterval *time.Duration,
	recordApp RecordAppFn,
) (Runtime, error) {
	opens := openport.NoPorts
	if nb.Forwards() {
		opens = openport.OpenPorts
	}
	planned := assembler.NewPlanned(
		assembler.New(
			assembler.GetArrowFn(getArrow), assembler.GetArrowFn(getDepArrow), readfault.Reading(axRuntime), v, nb, surfaces, os,
			assembler.ParentOfFn(parentOf),
		),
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
	repo.RunList = runlist.New(listRuntimeAggregates, repo.GetRuntime)
	repo.stopping = stopping.New(repo.GetState)
	runs := jobrun.New()
	repo.JobEnd = jobend.New(runs.End, listRuntimeAggregates, repo.GetRuntime, repo.stopping.Until)
	repo.Rest = rest.New(repo.GetRuntime, repo.stopping.Until)
	repo.Heritage = heritage.New(axRuntime, repo.GetRuntime, repo.Forget)
	repo.Remnant = remnant.New(repo.GetRuntime, w)
	repo.Launch = launch.Guarded(launch.New(axRuntime, planned, repo.GetRuntime), repo.RequireEnded, repo.Settle)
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
		Runs:                  runs,
		FollowPorts:           repo.exposure.Follow,
		StateChanged:          repo.stopping.Changed,
		Placement:             placement.New(w, placement.GetArrowFn(getArrow), placement.RecordAppFn(recordApp)),
	}
	repo.recovery = runtimeinternal.NewRecovery(axRuntime, w, repo.reactions)
	repo.reactions.PutOff = repo.recovery.PutOff

	if err := repo.react(); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
}

func (s *runtimeRepository) react() error {
	return errors.Join(
		runtimeinternal.RegisterReactions(s.axRuntime, s.reactions, s.wizard),
		siderun.SideRun(s.axRuntime, s.wizard, s.printout, s.drains, s.exposure.Follow, s.recovery.PutOff),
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
	takenAway func(
		ctx context.Context,
		ns domain.Namespace,
	) error,
) {
	s.recovery.RecoverTransients(ctx, s.listArrows, s.listRuntimeAggregates, endedLate, takenAway)
	s.exposure.StartRenewal(ctx)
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
		return "", readfault.Of(ns, err)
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
		return nil, readfault.Of(ns, err)
	}
	return &got, nil
}

func (s *runtimeRepository) ListenEnded(
	_ context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return ended.Listen(s.axRuntime, ns)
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

func (s *runtimeRepository) StopRenewal(
	ctx context.Context,
) error {
	return s.exposure.StopRenewal(ctx)
}
