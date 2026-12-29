package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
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
	// Shutdown stops the wizard, waits for the one-shot-method drain goroutines
	// to finish (see waitDrains), then drains the runtime aggregate. It does not
	// wait for the drain goroutine of an _execute or custom-method execution —
	// those are supervised processes meant to outlive the daemon's own shutdown,
	// so waiting for them here would defeat that. Every phase runs even when an
	// earlier one fails, and each gets its own share of ctx rather than all
	// three sharing it: a process that refuses to stop makes the wizard spend a
	// whole shared budget, and the aggregate would then drain on a dead context
	// — returning at once, leaving its remaining writes to land on an
	// already-closing store.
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
	hasDependents         HasDependentsFn
	listArrows            ListArrowsFn
	listRuntimeAggregates ListRuntimeAggregatesFn
	closeSurface          func(ns domain.Namespace)
	netbridge             netbridge.Netbridge
	drainWg               sync.WaitGroup // tracks only one-shot-method drains; see waitDrains
	drainMu               sync.Mutex
	drainClosed           bool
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
) (Runtime, error) {
	planned := plannedAssembler{assembler.New(assembler.GetArrowFn(getArrow), assembler.GetArrowFn(getDepArrow), axRuntime, v, nb, surfaces, os), getArrow, os}
	repo := &runtimeRepository{
		Hooks:                 runtimeinternal.NewHooks(axRuntime),
		axRuntime:             axRuntime,
		wizard:                w,
		netbridge:             nb,
		hasDependents:         hasDependents,
		listArrows:            listArrows,
		listRuntimeAggregates: listRuntimeAggregates,
		reconcileBadge:        ReconcileVersionBadge(getArrow, axRuntime),
	}
	repo.Launch = launch.New(axRuntime, planned, repo.GetRuntime)
	if surfaces != nil {
		repo.closeSurface = surfaces.Cleanup
	}

	hooks := runtimeinternal.CatalogHooks{
		MarkInstalled:         markInstalled,
		MarkUninstalled:       markUninstalled,
		MarkLastUsed:          markLastUsed,
		ReconcileVersionBadge: repo.reconcileBadge,
		RefreshManifest:       refreshManifest,
		Reassemble:            repo.Reassemble,
	}

	if err := runtimeinternal.RegisterReactions(
		axRuntime, withSurface(hooks, surfaces), w, repo.tryAddDrain,
	); err != nil {
		return nil, fmt.Errorf("runtime: register reactions: %w", err)
	}

	return repo, nil
}

// withSurface lets the drain probe and release the surfaces executions open.
func withSurface(
	hooks runtimeinternal.CatalogHooks,
	surfaces surface.Surface,
) runtimeinternal.CatalogHooks {
	if surfaces == nil {
		return hooks
	}
	hooks.SurfaceReady = func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool {
		return surfaces.Ready(ctx, surface.Spec{Mode: s.Mode, Namespace: ns, Dir: s.Dir}, s.Path)
	}
	hooks.CloseSurface = surfaces.Cleanup
	return hooks
}

// plannedAssembler hands every assembled run to wizard.Plan, which adds the
// steps the wizard itself runs for the method.
type plannedAssembler struct {
	assembler.Assembler
	getArrow GetArrowFn
	os       domain.OS
}

func (a plannedAssembler) Assemble(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	userVars map[string]string,
	opts ...assembler.AssembleOption,
) (assembler.ResolvedExecution, error) {
	resolved, err := a.Assembler.Assemble(ctx, ns, method, userVars, opts...)
	if err != nil {
		return resolved, err
	}
	arrow, err := a.getArrow(ctx, ns)
	if err != nil {
		return assembler.ResolvedExecution{}, fmt.Errorf("plan: %w", err)
	}
	resolved.Steps = wizardPkg.Plan(method, arrow, a.os, resolved.Steps)
	return resolved, nil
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
	var opts []runtimeinternal.RecoveryOption
	if s.closeSurface != nil {
		opts = append(opts, runtimeinternal.WithCloseSurface(s.closeSurface))
	}
	runtimeinternal.RecoverTransients(ctx, s.listArrows, s.listRuntimeAggregates, s.axRuntime, s.wizard, opts...)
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

func (s *runtimeRepository) Shutdown(ctx context.Context) error {
	return shutdown.Split(ctx, "runtime shutdown", []shutdown.Phase{
		{Name: "wizard", Run: s.shutdownWizard},
		{Name: "drain", Run: s.waitDrains},
		{Name: "aggregate", Run: s.axRuntime.Shutdown},
	})
}

func (s *runtimeRepository) shutdownWizard(ctx context.Context) error {
	if s.wizard == nil {
		return nil
	}
	return s.wizard.Shutdown(ctx)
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

func (s *runtimeRepository) Forget(ctx context.Context, ns domain.Namespace) error {
	if s.netbridge != nil {
		if err := s.netbridge.DeallocateByOwner(ctx, ns.String()); err != nil {
			return fmt.Errorf("forget runtime: release ports: %w", err)
		}
	}
	exists, err := s.axRuntime.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("forget runtime: %w", err)
	}
	if !exists {
		return nil
	}
	return apperrors.FromForget(s.axRuntime.Forget(ctx, ns.String()))
}
