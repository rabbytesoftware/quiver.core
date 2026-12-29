package assembler

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

// GetArrowFn is re-exported so runtime.go can use the type without importing assemblerinternal.
type GetArrowFn = assemblerinternal.GetArrowFn

// SocketProvider is re-exported for the same reason as GetArrowFn.
type SocketProvider = assemblerinternal.SocketProvider

type ParentOfFn func(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error)

// ResolvedExecution carries everything needed to begin an execution.
type ResolvedExecution struct {
	Steps       []domainStep.Step
	Variables   map[string]string
	AvailableIn []domain.ArrowState
	WorkDir     string
}

// Assembler translates a namespace + method into a concrete execution plan.
type Assembler interface {
	Assemble(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		userVars map[string]string,
		opts ...AssembleOption,
	) (ResolvedExecution, error)
}

// AssembleOption adjusts a single Assemble call.
type AssembleOption func(*assembleOptions)

type assembleOptions struct {
	targetRef string
	refuse    RefuseFn
}

type RefuseFn func(
	current *domainRuntime.ArrowRuntime,
	availableIn []domain.ArrowState,
	steps []domainStep.Step,
) error

func WithRefusal(
	refuse RefuseFn,
) AssembleOption {
	return func(o *assembleOptions) {
		o.refuse = refuse
	}
}

// WithTargetRef sets ${REF} to the ref an update is moving to, overriding the installed one.
func WithTargetRef(ref string) AssembleOption {
	return func(o *assembleOptions) {
		o.targetRef = ref
	}
}

type assemblerService struct {
	getArrow    GetArrowFn
	getDepArrow GetArrowFn
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	vault       vault.Vault
	netbridge   netbridge.Netbridge
	surfaces    assemblerinternal.SocketProvider
	os          domain.OS
	parentOf    ParentOfFn
}

func New(
	getArrow GetArrowFn,
	getDepArrow GetArrowFn,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	v vault.Vault,
	nb netbridge.Netbridge,
	surfaces assemblerinternal.SocketProvider,
	os domain.OS,
	parentOf ParentOfFn,
) Assembler {
	return &assemblerService{
		getArrow:    getArrow,
		getDepArrow: getDepArrow,
		axRuntime:   axRuntime,
		vault:       v,
		netbridge:   nb,
		surfaces:    surfaces,
		os:          os,
		parentOf:    parentOf,
	}
}

func (a *assemblerService) Assemble(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	userVars map[string]string,
	opts ...AssembleOption,
) (ResolvedExecution, error) {
	var o assembleOptions
	for _, apply := range opts {
		apply(&o)
	}

	arrow, err := a.getArrow(ctx, ns)
	if err != nil {
		if errors.Is(err, asynxModels.ErrNotFound) {
			return ResolvedExecution{}, fmt.Errorf(
				"assemble: %w", apperrors.ErrNotFound,
			)
		}

		return ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}

	target, err := assemblerinternal.ResolveTarget(arrow, a.os)
	if err != nil {
		return ResolvedExecution{}, err
	}

	steps, availableIn, err := assemblerinternal.StepsForMethod(
		target,
		method,
	)
	if err != nil {
		return ResolvedExecution{}, err
	}

	refused := a.refusal(ctx, ns, o.refuse, availableIn, steps)
	ports := a.netbridge
	if refused != nil {
		ports = nil
	}
	ref := cmp.Or(o.targetRef, arrow.Resolved.RefOr(ns.Ref()))
	parentFolder := ""
	if arrow.Extends != nil && refused == nil {
		parentFolder, err = a.parentFolder(ctx, ns, method, ref, *arrow)
	}
	if err != nil {
		return ResolvedExecution{}, fmt.Errorf("assemble %s: %w", ns, err)
	}

	vars, err := assemblerinternal.ResolveVariables(
		ctx,
		ns,
		arrow,
		target,
		a.os,
		a.getDepArrow,
		a.axRuntime,
		a.vault,
		ports,
		a.surfaces,
		userVars,
		steps,
	)
	if err != nil {
		return ResolvedExecution{}, err
	}
	if refused != nil {
		return ResolvedExecution{}, refused
	}
	vars[domain.VarRef] = ref
	if parentFolder != "" {
		vars[domain.VarParentPath] = parentFolder
	}

	var workDir string
	if a.vault != nil {
		workDir, err = a.vault.WorkDir(ctx, ns)
		if err != nil {
			return ResolvedExecution{}, assemblerinternal.WorkDirError(ns, err)
		}
	}

	return ResolvedExecution{
		Steps:       steps,
		Variables:   vars,
		AvailableIn: availableIn,
		WorkDir:     workDir,
	}, nil
}

func (a *assemblerService) parentFolder(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	ref string,
	extension domain.Arrow,
) (string, error) {
	parent, isPlaced, err := a.parentOf(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("parent: %w", err)
	}
	leaves := method == domain.MethodStop || method == domain.MethodUninstall
	if !leaves {
		extension.Namespace, extension.Resolved.Ref = ns, ref
		err = a.requireAccepted(ctx, extension, parent)
	}
	if err != nil || !isPlaced {
		return "", err
	}
	folder, err := a.vault.WorkDir(ctx, parent)
	if err != nil {
		return "", assemblerinternal.WorkDirError(parent, err)
	}
	return folder, nil
}

func (a *assemblerService) requireAccepted(
	ctx context.Context,
	extension domain.Arrow,
	parent domain.Namespace,
) error {
	missing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{extension.Extends.Arrow})
	if parent == "" {
		return missing
	}
	runtime, err := a.axRuntime.Get(ctx, parent.String())
	if err != nil && !errors.Is(err, asynxModels.ErrNotFound) {
		return fmt.Errorf("state of %s: %w", parent, err)
	}
	if !runtime.State.TakesExtensions() {
		return missing
	}
	version, err := a.getArrow(ctx, parent)
	if err != nil {
		return fmt.Errorf("read %s: %w", parent, err)
	}
	return apperrors.FromExtensionFit(
		extension.Namespace,
		manifold.ExtensionFit([]domain.Arrow{*version}, extension.Extends.Arrow, extension, a.os),
	)
}

func (a *assemblerService) refusal(
	ctx context.Context,
	ns domain.Namespace,
	refuse RefuseFn,
	availableIn []domain.ArrowState,
	steps []domainStep.Step,
) error {
	if refuse == nil {
		return nil
	}
	row, err := a.axRuntime.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return refuse(nil, availableIn, steps)
	}
	if err != nil {
		return nil
	}
	return refuse(&row, availableIn, steps)
}
