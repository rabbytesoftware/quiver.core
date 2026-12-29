package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Runtime interface {
	BeginInstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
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
	// BeginUpdate begins ns's update steps with ${REF} set to targetRef, the
	// ref the update began toward; an empty one leaves ${REF} at the
	// installed ref.
	BeginUpdate(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
		targetRef string,
	) error

	RuntimeExists(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)

	Start(
		ctx context.Context,
	)
	Shutdown(
		ctx context.Context,
	) error

	OnRuntimeEnded(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	// OnRuntimeEndedDurable is OnRuntimeEnded delivered durably, for
	// observers that only project the event outward.
	OnRuntimeEndedDurable(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeBegun(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeRecovered(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeDetached(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimePIDRecorded(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeSurfaceSet(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeOutdated(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeOutdatedCleared(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeStepAdvanced(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimePreinstalled(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeProgressed(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	))
	ChangeDownload(
		ns domain.Namespace,
		change domainRuntime.DownloadChange,
	) error
	CancelDownload(
		ns domain.Namespace,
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
	MarkOutdated(
		ctx context.Context,
		ns domain.Namespace,
		addedDeps []domain.Namespace,
		removedDeps []domain.Namespace,
	) error
	// ClearVersionBadge takes a version-drift Outdated back to Ready once an
	// advance has landed; an Outdated carrying a PendingDepSync, or any other
	// state, is left alone.
	ClearVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
	// ReconcileVersionBadge re-derives ns's version badge from its catalog
	// row as the row stands now: Outdated while it has something available,
	// Ready otherwise. The update bracket calls it once an update settled.
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
	// MarkReady lands ns's runtime aggregate at Ready without an install ever
	// having run, the same outcome MarkPreinstalled records for a preinstalled
	// detection.
	MarkReady(
		ctx context.Context,
		ns domain.Namespace,
	) error
	TakeOver(
		ctx context.Context,
		row *domain.Arrow,
		lastRun *domainRuntime.Return,
	) error
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type runtimeRepository struct {
	launch.Launch
	runtimeinternal.Hooks

	axRuntime             asynx.Asynx[domainRuntime.ArrowRuntime]
	reconcileBadge        func(ctx context.Context, ns domain.Namespace) error
	wizard                wizardPkg.Wizard
	vault                 vault.Vault
	hasDependents         HasDependentsFn
	listArrows            ListArrowsFn
	listRuntimeAggregates ListRuntimeAggregatesFn
	hooks                 runtimeinternal.CatalogHooks
	netbridge             netbridge.Netbridge
	drainWg               sync.WaitGroup // tracks only one-shot-method drains; see waitDrains
	drainMu               sync.Mutex
	drainClosed           bool
	onProgressed          []func(ctx context.Context, rt domainRuntime.ArrowRuntime)
}

func New(
	getArrow GetArrowFn,
	getDepArrow GetArrowFn,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	surfaces surface.Surface,
	nb netbridge.Netbridge,
	v vault.Vault,
	markInstalled MarkInstalledFn,
	markUninstalled MarkUninstalledFn,
	markLastUsed MarkLastUsedFn,
	hasDependents HasDependentsFn,
	listArrows ListArrowsFn,
	os domain.OS,
	listRuntimeAggregates ListRuntimeAggregatesFn,
	refreshManifest RefreshManifestFn,
	parentOf ParentOfFn,
) (Runtime, error) {
	planned := assembler.NewPlanned(
		assembler.New(assembler.GetArrowFn(getArrow), assembler.GetArrowFn(getDepArrow), readfault.Reading(axRuntime), v, nb, surfaces, os, parentOf),
		assembler.GetArrowFn(getArrow),
		os,
	)
	surfaceReady, closeSurface := assembler.SurfaceHooks(surfaces)
	repo := &runtimeRepository{
		Hooks:                 runtimeinternal.NewHooks(axRuntime),
		axRuntime:             axRuntime,
		wizard:                w,
		vault:                 v,
		netbridge:             nb,
		hasDependents:         hasDependents,
		listArrows:            listArrows,
		listRuntimeAggregates: listRuntimeAggregates,
		reconcileBadge:        ReconcileVersionBadge(getArrow, axRuntime),
	}
	repo.Launch = launch.New(axRuntime, planned, repo.GetRuntime)

	repo.hooks = runtimeinternal.CatalogHooks{
		MarkInstalled:         markInstalled,
		MarkUninstalled:       markUninstalled,
		MarkLastUsed:          markLastUsed,
		ReconcileVersionBadge: repo.reconcileBadge,
		RefreshManifest:       refreshManifest,
		Reassemble:            repo.Reassemble,
		SurfaceReady:          surfaceReady,
		CloseSurface:          closeSurface,
		Progressed:            repo.progressed,
	}

	if err := runtimeinternal.RegisterReactions(axRuntime, repo.hooks, w, repo.tryAddDrain); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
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

func (s *runtimeRepository) Start(ctx context.Context) {
	runtimeinternal.RecoverTransients(ctx, s.listArrows, s.listRuntimeAggregates, s.axRuntime, s.wizard, s.hooks, s.tryAddDrain)
}

// tryAddDrain registers one drain goroutine, if Shutdown should wait for it.
// Returns (nil, false) if Shutdown has already closed the gate — the caller
// must not start the goroutine. Otherwise it returns (done, true): done must
// be called when the goroutine exits, but is only wired into s.drainWg for a
// one-shot method (_install, _uninstall, _update, _stop). A drain for
// _execute or a custom method — a supervised process that survives the
// daemon's own shutdown, per wizard.Shutdown's own contract — gets a no-op
// done instead, so waitDrains never waits on a goroutine that only returns
// once that survivor's Events() channel closes, which during shutdown it
// correctly never does.
func (s *runtimeRepository) tryAddDrain(method string) (func(), bool) {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	if s.drainClosed {
		return nil, false
	}
	if !wizardPkg.IsOneShotMethod(method) {
		return func() {}, true
	}
	s.drainWg.Add(1)
	return s.drainWg.Done, true
}

// waitDrains closes the drain gate, then waits only for the one-shot-method
// drain goroutines already past it (_install, _uninstall, _update, _stop) —
// bounded by ctx, which carries this phase's own share of the shutdown budget
// rather than whatever the wizard left behind. It does not wait for the drain
// goroutine of an _execute or custom-method execution: that goroutine only
// returns once its Execution's Events() channel closes, which happens when
// wizard.Shutdown lets that execution finish — and per wizard.Shutdown's own
// contract, a supervised process like this is deliberately left running, not
// finished, so waiting for it here would just re-introduce the same bug one
// layer up.
//
// The bound on the drains it does wait for is still not optional. A one-shot
// execution's drain goroutine is only guaranteed to finish once wizard.Shutdown
// itself returns, and wizard.Shutdown can report a timeout for that same
// execution — leaving its drainExecution partner still ranging and still
// counted here. An unbounded Wait would therefore hang the whole shutdown
// sequence in exactly the case the caller gave us a deadline for.
func (s *runtimeRepository) waitDrains(ctx context.Context) error {
	s.drainMu.Lock()
	s.drainClosed = true
	s.drainMu.Unlock()

	done := make(chan struct{})
	go func() {
		s.drainWg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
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
	s.showDownload(&got)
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
	return s.markReady(ctx, ns, nil)
}

func (s *runtimeRepository) markReady(
	ctx context.Context,
	ns domain.Namespace,
	lastRun *domainRuntime.Return,
) error {
	_, err := s.axRuntime.SendWait(ctx, runtimecmds.RecordPreinstalled{Namespace: ns, LastReturn: lastRun})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("mark ready %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("mark ready %s: %w", ns, err)
}

func (s *runtimeRepository) TakeOver(
	ctx context.Context,
	row *domain.Arrow,
	lastRun *domainRuntime.Return,
) error {
	if err := s.markReady(ctx, row.Namespace, lastRun); err != nil {
		return err
	}
	folder, err := s.vault.WorkDir(ctx, row.Namespace)
	if err != nil {
		return fmt.Errorf("take over %s: %w", row.Namespace, err)
	}
	s.wizard.PlaceEntries(ctx, row, folder)
	return nil
}

func (s *runtimeRepository) OnRuntimeProgressed(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) {
	s.onProgressed = append(s.onProgressed, fn)
}

func (s *runtimeRepository) progressed(
	ctx context.Context,
	ns domain.Namespace,
) {
	rt, err := s.GetRuntime(ctx, ns)
	if err != nil || rt == nil {
		slog.DebugContext(ctx, "runtime: progress of a run that can't be read", "ns", ns, "err", err)
		return
	}
	for _, fn := range s.onProgressed {
		fn(ctx, *rt)
	}
}

func (s *runtimeRepository) showDownload(
	rt *domainRuntime.ArrowRuntime,
) {
	if s.wizard == nil || rt.Execution == nil {
		return
	}
	running := slices.IndexFunc(rt.Execution.Steps, func(
		step domainRuntime.StepProgress,
	) bool {
		return step.Status == domainRuntime.StepStatusRunning
	})
	turn, isInLine := s.wizard.Downloads().TurnOf(rt.Ref.String())
	if running < 0 || !isInLine {
		return
	}
	execution := *rt.Execution
	execution.Steps = slices.Clone(execution.Steps)
	execution.Steps[running].Download = &domainRuntime.Download{
		State:    string(turn.State),
		Place:    turn.Place,
		Received: turn.Received,
		Total:    turn.Total,
	}
	rt.Execution = &execution
}

func (s *runtimeRepository) ChangeDownload(
	ns domain.Namespace,
	change domainRuntime.DownloadChange,
) error {
	return downloadFailure(ns, s.wizard.Downloads().Change(ns.String(), fns.Change(change)))
}

func (s *runtimeRepository) CancelDownload(
	ns domain.Namespace,
) error {
	return downloadFailure(ns, s.wizard.Downloads().Cancel(ns.String()))
}

func downloadFailure(
	ns domain.Namespace,
	err error,
) error {
	if errors.Is(err, fns.ErrNotInLine) {
		return fmt.Errorf("download of %s: %w: %w", ns, apperrors.ErrNotFound, err)
	}
	return err
}
