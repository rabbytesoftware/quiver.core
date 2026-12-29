package assembler

import (
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal/parentfolder"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

// GetArrowFn is re-exported so runtime.go can use the type without importing assemblerinternal.
type GetArrowFn = assemblerinternal.GetArrowFn

// SocketProvider is re-exported for the same reason as GetArrowFn.
type SocketProvider = assemblerinternal.SocketProvider

type ParentOfFn = parentfolder.ParentOfFn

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
	parents     parentfolder.ParentFolder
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
		parents:     parentfolder.New(parentOf, getArrow, axRuntime, v, os),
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

	vars, err := assemblerinternal.ResolveVariables(
		ctx,
		ns,
		arrow,
		target,
		a.os,
		a.getDepArrow,
		a.axRuntime,
		a.vault,
		a.netbridge,
		a.surfaces,
		userVars,
		steps,
	)
	if err != nil {
		return ResolvedExecution{}, err
	}
	if o.targetRef != "" {
		vars[domain.VarRef] = o.targetRef
	}
	if err := a.addParentFolder(ctx, ns, method, arrow, vars); err != nil {
		return ResolvedExecution{}, fmt.Errorf("assemble %s: %w", ns, err)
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

func (a *assemblerService) addParentFolder(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	arrow *domain.Arrow,
	vars map[string]string,
) error {
	if arrow.Extends == nil {
		return nil
	}
	extension := *arrow
	extension.Namespace, extension.Resolved.Ref = ns, vars[domain.VarRef]
	leaves := method == domain.MethodStop || method == domain.MethodUninstall
	folder, err := a.parents.Of(ctx, extension, leaves)
	if err != nil || folder == "" {
		return err
	}
	vars[domain.VarParentPath] = folder
	return nil
}
