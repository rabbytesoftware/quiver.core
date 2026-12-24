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
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Assembler interface {
	Assemble(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		userVars map[string]string,
		opts ...AssembleOption,
	) (ResolvedExecution, error)
}

type assemblerService struct {
	getArrow  GetArrowFn
	variables assemblerinternal.Variables
	extension *extensionRun
	os        domain.OS
}

func New(
	getArrow GetArrowFn,
	getDepArrow GetArrowFn,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	v vault.Vault,
	nb Ports,
	surfaces SocketProvider,
	os domain.OS,
	parentOf ParentOfFn,
) Assembler {
	variables := assemblerinternal.NewVariables(getDepArrow, axRuntime, v, nb, surfaces, os)
	return &assemblerService{
		getArrow:  getArrow,
		variables: variables,
		extension: &extensionRun{
			family:  &family{parentOf: parentOf, getArrow: getArrow, axRuntime: axRuntime, vault: v, os: os},
			folders: variables.DependencyFolders,
			os:      os,
		},
		os: os,
	}
}

func (a *assemblerService) Assemble(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	userVars map[string]string,
	opts ...AssembleOption,
) (ResolvedExecution, error) {
	options := assembleOptionsOf(opts)
	arrow, err := options.arrowOf(ctx, ns, a.getArrow)
	if errors.Is(err, asynxModels.ErrNotFound) {
		return ResolvedExecution{}, fmt.Errorf("assemble: %w", apperrors.ErrNotFound)
	}
	if err != nil {
		return ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	target, err := assemblerinternal.ResolveTarget(arrow, a.os)
	if err != nil {
		return ResolvedExecution{}, err
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(target, method)
	if err != nil {
		return ResolvedExecution{}, err
	}
	requested := run{
		ns: ns, arrow: arrow, target: target, method: method, steps: steps, isPlanned: options.manifest != nil,
	}
	filled, err := a.fillIn(ctx, requested, userVars, options)
	if err != nil {
		return ResolvedExecution{}, err
	}
	return ResolvedExecution{
		Steps:       filled.steps,
		Variables:   filled.vars,
		AvailableIn: availableIn,
		WorkDir:     filled.vars[domain.VarWorkdir],
		LeftOut:     filled.leftOut,
	}, nil
}

func (a *assemblerService) fillIn(
	ctx context.Context,
	requested run,
	userVars map[string]string,
	options assembleOptions,
) (filling, error) {
	isExtension, err := a.extension.is(ctx, requested)
	if err != nil {
		return filling{}, fmt.Errorf("assemble: %w", err)
	}
	if isExtension {
		return a.fillInExtension(ctx, requested, userVars, options)
	}
	vars, err := a.resolve(ctx, requested, userVars, options)
	if err != nil {
		return filling{}, err
	}
	return filling{steps: requested.steps, vars: vars}, nil
}

func (a *assemblerService) fillInExtension(
	ctx context.Context,
	requested run,
	userVars map[string]string,
	options assembleOptions,
) (filling, error) {
	if err := a.extension.requireAccepted(ctx, requested); err != nil {
		return filling{}, fmt.Errorf("assemble: %w", err)
	}
	vars, err := a.resolve(ctx, requested, userVars, options)
	if err != nil {
		return filling{}, err
	}
	filled, err := a.extension.filledIn(ctx, requested, vars)
	if err != nil {
		return filling{}, fmt.Errorf("assemble: %w", err)
	}
	return filled, nil
}

func (a *assemblerService) resolve(
	ctx context.Context,
	requested run,
	userVars map[string]string,
	options assembleOptions,
) (map[string]string, error) {
	resolve := options.resolverOf(a.variables)
	vars, err := resolve(ctx, requested.ns, requested.arrow, requested.method, requested.steps, userVars)
	if err != nil {
		return nil, err
	}
	vars[domain.VarRef] = cmp.Or(options.targetRef, vars[domain.VarRef])
	return vars, nil
}
