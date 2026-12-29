package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/google/uuid"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/methodlist"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/openport"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/runlist"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/stopping"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Runtime interface {
	runlist.RunList

	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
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
	ReserveExecution(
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
	Methods(
		arrow domain.Arrow,
	) []domain.MethodEntry
	StopRenewal(
		ctx context.Context,
	) error
}

type runtimeRepository struct {
	runlist.RunList

	axRuntime             asynx.Asynx[domainRuntime.ArrowRuntime]
	reconcileBadge        func(ctx context.Context, ns domain.Namespace) error
	wizard                wizardPkg.Wizard
	assembler             assembler.Assembler
	hasDependents         HasDependentsFn
	listArrows            ListArrowsFn
	listRuntimeAggregates ListRuntimeAggregatesFn
	closeSurface          func(ns domain.Namespace)
	nb                    Ports
	exposure              exposure.Exposure
	turns                 turn.Turn[domain.Namespace]
	stopping              stopping.Stopping
	opens                 func(
		arrow domain.Arrow,
		target domain.Target,
		method string,
	) []string
	os          domain.OS
	drainWg     sync.WaitGroup // tracks only one-shot-method drains; see waitDrains
	drainMu     sync.Mutex
	drainClosed bool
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
	hasDependents HasDependentsFn,
	listArrows ListArrowsFn,
	os domain.OS,
	listRuntimeAggregates ListRuntimeAggregatesFn,
	refreshManifest RefreshManifestFn,
) (Runtime, error) {
	opens := openport.NoPorts
	if nb.Forwards() {
		opens = openport.OpenPorts
	}
	repo := &runtimeRepository{
		axRuntime:             axRuntime,
		wizard:                w,
		assembler:             plannedAssembler{assembler.New(assembler.GetArrowFn(getArrow), assembler.GetArrowFn(getDepArrow), axRuntime, v, nb, surfaces, os), getArrow, opens, os},
		nb:                    nb,
		turns:                 turn.New[domain.Namespace](),
		opens:                 opens,
		os:                    os,
		hasDependents:         hasDependents,
		listArrows:            listArrows,
		listRuntimeAggregates: listRuntimeAggregates,
		reconcileBadge:        ReconcileVersionBadge(getArrow, axRuntime),
	}
	repo.exposure = exposure.New(nb, repo.GetRuntime)
	repo.RunList = runlist.New(listRuntimeAggregates, repo.GetRuntime)
	repo.stopping = stopping.New(repo.GetState)
	if surfaces != nil {
		repo.closeSurface = surfaces.Cleanup
	}

	hooks := runtimeinternal.CatalogHooks{
		MarkInstalled:         markInstalled,
		MarkUninstalled:       markUninstalled,
		MarkLastUsed:          markLastUsed,
		ReconcileVersionBadge: repo.reconcileBadge,
		RefreshManifest:       refreshManifest,
		Reassemble:            repo.reassemble,
		FollowPorts:           repo.exposure.Follow,
		StateChanged:          repo.stopping.Changed,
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

func (s *runtimeRepository) reassemble(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) ([]domainStep.Step, error) {
	var opts []assembler.AssembleOption
	if method == domain.MethodUpdate {
		opts = append(opts, assembler.WithTargetRef(vars[domain.VarRef]))
	}
	resolved, err := s.assembler.Assemble(ctx, ns, method, answersOf(vars), opts...)
	if err != nil {
		return nil, fmt.Errorf("reassemble %s: %w", method, err)
	}
	return resolved.Steps, nil
}

// answersOf keeps the values a run was given, dropping the ones Quiver
// computed for it: a retry computes those again.
func answersOf(
	vars map[string]string,
) map[string]string {
	answers := make(map[string]string, len(vars))
	for name, value := range vars {
		if domain.IsReservedVariable(name) || strings.Contains(name, domain.NamespaceSeparator) {
			continue
		}
		answers[name] = value
	}
	return answers
}

// plannedAssembler hands every assembled run to wizard.Plan, which adds the
// steps the wizard itself runs for the method.
type plannedAssembler struct {
	assembler.Assembler
	getArrow GetArrowFn
	opens    assembler.OpensFn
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
	resolved.Opens = a.opens(*arrow, arrow.Targets[a.os], method)
	resolved.Steps = wizardPkg.Plan(method, arrow, a.os, resolved.Steps)
	return resolved, nil
}

// MarkPreinstalled returns a function that lands ns's runtime aggregate at
// Ready without an install, for an arrow whose preinstalled lifecycle found it
// already present on this machine. It is idempotent: a namespace already Ready
// stays Ready, with whatever return history it had.
//
// It is a function over the aggregate rather than a method on Runtime because
// the arrow repository needs it before runtime.New can be called at all —
// runtime.New itself takes the arrow repository's MarkInstalled and friends, so
// the two cannot each be constructed first. Handing out a closure over
// axRuntime breaks that cycle in the same shape repositories/container.go's
// arrowGetter already breaks it in the other direction.
//
// The send is a SendWait. Its one caller is arrowService.Add, running on the
// caller's own goroutine rather than inside an asynx worker, so waiting here
// blocks nobody: the cross-instance circular wait documented on
// internal/app/container.go's newAsynx needs an arrow worker blocked on a
// runtime send, which this deliberately is not. Waiting is also the point —
// Add must not write the catalog row until the runtime already reads Ready.
func MarkPreinstalled(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		_, err := axRuntime.SendWait(ctx, runtimecmds.RecordPreinstalled{Namespace: ns})
		if err == nil {
			return nil
		}
		if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
			return fmt.Errorf("mark preinstalled %s: %w", ns, apperrors.ErrStateViolation)
		}

		return fmt.Errorf("mark preinstalled %s: %w", ns, err)
	}
}

// ForgetPreinstalled returns a function that clears ns's runtime aggregate
// entirely, for the one moment Add's preinstalled path needs it: a probe that
// finds nothing for a namespace that is not yet catalogued. Without this, a
// prior Add that reached MarkPreinstalled but died before its catalog row was
// ever written (a crash, a store error) leaves a Ready runtime behind that no
// later Add — including one whose own probe finds nothing — ever revisits,
// because nothing in this codebase reconciles a runtime against a catalog row
// that was never written. A negative probe on an uncatalogued namespace is the
// one place that orphan can still be observed, so it is the one place that
// clears it.
//
// It is built the same way MarkPreinstalled is, as a closure over axRuntime
// rather than a method on Runtime, for the same construction-order reason:
// the arrow repository needs this before runtime.New can be called at all.
// The existence check mirrors Runtime.Forget's own — Asynx's Forget on an
// aggregate that was never written is not something this path needs to ask
// for, and the common case (no prior attempt ever detected anything) hits
// exactly that branch.
func ForgetPreinstalled(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		exists, err := axRuntime.Exists(ctx, ns.String())
		if err != nil {
			return fmt.Errorf("forget preinstalled %s: %w", ns, err)
		}
		if !exists {
			return nil
		}
		if err := axRuntime.Forget(ctx, ns.String()); err != nil {
			return fmt.Errorf("forget preinstalled %s: %w", ns, err)
		}
		return nil
	}
}

// stateViolation builds an ErrStateViolation naming the operation and the
// arrow's current state, so the user sees why a transition was rejected.
func (s *runtimeRepository) stateViolation(ctx context.Context, op string, ns domain.Namespace) error {
	state, _ := s.GetState(ctx, ns)
	return apperrors.NewStateViolation(op, string(state))
}

// methodOp turns a runtime method name into the verb shown to the user.
func methodOp(method string) string {
	op := strings.TrimPrefix(method, "_")
	if op == "execute" {
		return "run"
	}
	return op
}

func (s *runtimeRepository) inTurn(
	ctx context.Context,
	ns domain.Namespace,
	stage string,
	begin func() error,
) error {
	done, err := s.turns.Take(ctx, ns)
	if err != nil {
		return fmt.Errorf("%s: %w", stage, err)
	}
	defer done()
	return begin()
}

func (s *runtimeRepository) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return s.inTurn(ctx, order.Namespace, "prepare "+methodOp(order.Method), func() error { return s.prepare(ctx, order) })
}

func (s *runtimeRepository) prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if err := s.assembler.Preview(ctx, order); err != nil {
		return fmt.Errorf("prepare %s: %w", methodOp(order.Method), err)
	}
	return nil
}

func (s *runtimeRepository) BeginInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	return s.inTurn(ctx, ns, "begin install", func() error { return s.install(ctx, ns, vars) })
}

func (s *runtimeRepository) install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	resolved, err := s.assembler.Assemble(ctx, ns, domain.MethodInstall, vars)
	if err != nil {
		return fmt.Errorf("begin install: %w", err)
	}
	_, err = s.axRuntime.Send(ctx, runtimecmds.BeginInstall{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	if err != nil {
		if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
			return s.stateViolation(ctx, "install", ns)
		}
		return fmt.Errorf("begin install: %w", err)
	}
	return nil
}

func (s *runtimeRepository) BeginExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	return s.inTurn(ctx, ns, "begin execution", func() error { return s.execute(ctx, ns, method, vars) })
}

func (s *runtimeRepository) execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	run, err := s.execution(ctx, ns, method, vars)
	if err != nil {
		return fmt.Errorf("begin execution: %w", err)
	}
	_, err = s.axRuntime.Send(ctx, run)
	return s.answerSendError(ctx, ns, "begin execution", methodOp(method), err)
}

func (s *runtimeRepository) ReserveExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	return s.inTurn(ctx, ns, "reserve execution", func() error { return s.reserveExecution(ctx, ns, method, vars) })
}

func (s *runtimeRepository) reserveExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	_, err := s.assembler.Assemble(ctx, ns, method, vars)
	if err != nil {
		return fmt.Errorf("reserve execution: %w", err)
	}
	return nil
}

func (s *runtimeRepository) BeginService(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return s.inTurn(ctx, ns, "begin service", func() error { return s.serve(ctx, ns) })
}

func (s *runtimeRepository) serve(
	ctx context.Context,
	ns domain.Namespace,
) error {
	run, err := s.execution(ctx, ns, domain.MethodExecute, nil)
	if err != nil {
		return fmt.Errorf("begin service: %w", err)
	}
	run.Service = true
	_, err = s.axRuntime.Send(ctx, run)
	return s.answerSendError(ctx, ns, "begin service", methodOp(domain.MethodExecute), err)
}

func (s *runtimeRepository) execution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) (runtimecmds.BeginExecution, error) {
	resolved, err := s.assembler.Assemble(ctx, ns, method, vars)
	if err != nil {
		return runtimecmds.BeginExecution{}, err
	}
	return runtimecmds.BeginExecution{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Method:      method,
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		AvailableIn: resolved.AvailableIn,
		WorkDir:     resolved.WorkDir,
		Ports:       resolved.Opens,
	}, nil
}

func (s *runtimeRepository) answerSendError(
	ctx context.Context,
	ns domain.Namespace,
	stage string,
	op string,
	err error,
) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return s.stateViolation(ctx, op, ns)
	}
	return fmt.Errorf("%s: %w", stage, err)
}

func (s *runtimeRepository) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return s.inTurn(ctx, ns, "begin stop", func() error { return s.stop(ctx, ns) })
}

func (s *runtimeRepository) stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	resolved, err := s.assembler.Assemble(ctx, ns, domain.MethodStop, nil)
	if err != nil {
		if !errors.Is(err, apperrors.ErrMethodNotFound) {
			return fmt.Errorf("begin stop: %w", err)
		}
		resolved = assembler.ResolvedExecution{}
	}
	cmd := runtimecmds.BeginStop{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	}
	// Retry on ErrPipelineFailed: drainExecution goroutine may concurrently send
	// AdvanceStep/RecordPID events, causing an OCC conflict. ErrValidation is never
	// retried — it means the arrow is not in a stoppable state.
	for range 5 {
		_, err = s.axRuntime.Send(ctx, cmd)
		if err == nil {
			return nil
		}
		if errors.Is(err, asynxModels.ErrValidation) {
			return s.stateViolation(ctx, "stop", ns)
		}
		if !errors.Is(err, asynxModels.ErrPipelineFailed) {
			return err
		}
	}
	return apperrors.ErrStateViolation
}

func (s *runtimeRepository) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	return s.inTurn(ctx, ns, "begin uninstall", func() error { return s.uninstall(ctx, ns, vars) })
}

func (s *runtimeRepository) uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	resolved, err := s.assembler.Assemble(ctx, ns, domain.MethodUninstall, vars)
	if err != nil {
		return fmt.Errorf("begin uninstall: %w", err)
	}
	_, err = s.axRuntime.Send(ctx, runtimecmds.BeginUninstall{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	if err != nil {
		if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
			return s.stateViolation(ctx, "uninstall", ns)
		}
		return fmt.Errorf("begin uninstall: %w", err)
	}
	return nil
}

func (s *runtimeRepository) BeginUpdate(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
	targetRef string,
) error {
	return s.inTurn(ctx, ns, "begin update", func() error { return s.update(ctx, ns, vars, targetRef) })
}

func (s *runtimeRepository) update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
	targetRef string,
) error {
	resolved, err := s.assembler.Assemble(ctx, ns, domain.MethodUpdate, vars, assembler.WithTargetRef(targetRef))
	if err != nil {
		return fmt.Errorf("begin update: %w", err)
	}
	_, err = s.axRuntime.Send(ctx, runtimecmds.BeginUpdate{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	if err != nil {
		if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
			return s.stateViolation(ctx, "update", ns)
		}
		return fmt.Errorf("begin update: %w", err)
	}
	return nil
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
	s.exposure.StartRenewal(ctx)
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

func (s *runtimeRepository) OnRuntimeEnded(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	_, err := s.axRuntime.Subscribe(asynx.Topic("runtime.ended.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		fn(ctx, evt.Aggregate)
	})
	return err
}

// OnRuntimeEndedDurable is OnRuntimeEnded for observers that only project the
// event outward (the hub): delivered durably, so a restart replays what was
// still unacknowledged. The update bracket's reaction uses OnRuntimeEnded
// instead, because settling an update twice is not harmless.
func (s *runtimeRepository) OnRuntimeEndedDurable(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.ended.*", fn)
}

func (s *runtimeRepository) OnRuntimeBegun(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.begun.*", fn)
}

func (s *runtimeRepository) OnRuntimeRecovered(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.recovered.*", fn)
}

func (s *runtimeRepository) OnRuntimeDetached(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.detached.*", fn)
}

func (s *runtimeRepository) OnRuntimePIDRecorded(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.pid_recorded.*", fn)
}

func (s *runtimeRepository) OnRuntimeSurfaceSet(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.surface_set.*", fn)
}

func (s *runtimeRepository) OnRuntimeOutdated(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.outdated.*", fn)
}

func (s *runtimeRepository) OnRuntimeOutdatedCleared(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.outdated_cleared.*", fn)
}

func (s *runtimeRepository) OnRuntimeStepAdvanced(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.step_advanced.*", fn)
}

func (s *runtimeRepository) OnRuntimePreinstalled(fn func(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
),
) error {
	return s.onDurable("runtime.preinstalled.*", fn)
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

func (s *runtimeRepository) Forget(ctx context.Context, ns domain.Namespace) error {
	if err := s.nb.Release(ctx, ns.String()); err != nil {
		return fmt.Errorf("forget runtime: release ports: %w", err)
	}
	exists, err := s.axRuntime.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("forget runtime: %w", err)
	}
	if !exists {
		return nil
	}
	if err := apperrors.FromForget(s.axRuntime.Forget(ctx, ns.String())); err != nil {
		return err
	}
	s.stopping.Changed(ns)
	return nil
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

func (s *runtimeRepository) onDurable(
	topic string,
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return bind.OnEvent(s.axRuntime, asynx.Topic(topic), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) error {
		fn(ctx, evt.Aggregate)
		return nil
	})
}
