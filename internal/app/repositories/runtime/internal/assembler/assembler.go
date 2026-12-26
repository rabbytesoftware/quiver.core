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
		order domainRuntime.RunOrder,
	) (domainRuntime.ResolvedExecution, error)
	Preview(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (domainRuntime.ResolvedExecution, error)
}

type assemblerService struct {
	getArrow    GetArrowFn
	getDepArrow GetArrowFn
	variables   assemblerinternal.Variables
	extension   *extensionRun
	os          domain.OS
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
		getArrow:    getArrow,
		getDepArrow: getDepArrow,
		variables:   variables,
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
	order domainRuntime.RunOrder,
) (domainRuntime.ResolvedExecution, error) {
	return a.resolved(ctx, order, filling{resolve: a.variables.Resolve, awaited: awaitsNobody})
}

func (a *assemblerService) Preview(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (domainRuntime.ResolvedExecution, error) {
	return a.resolved(ctx, order, filling{resolve: a.variables.Preview, awaited: a.withoutRow})
}

func (a *assemblerService) resolved(
	ctx context.Context,
	order domainRuntime.RunOrder,
	by filling,
) (domainRuntime.ResolvedExecution, error) {
	arrow, err := a.getArrow.ManifestOf(ctx, order)
	if errors.Is(err, asynxModels.ErrNotFound) {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", apperrors.ErrNotFound)
	}
	if err != nil {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	target, err := assemblerinternal.ResolveTarget(arrow, a.os)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(arrow, a.os, order.Method)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	requested := run{
		ns: order.Namespace, arrow: arrow, target: target, method: order.Method, steps: steps, isPlanned: order.Manifest != nil,
		awaited: by.awaited(ctx, target),
	}
	if order.Recorded != nil {
		return a.resolveRecorded(ctx, requested, availableIn, *order.Recorded)
	}
	filled, err := a.fillIn(ctx, requested, order, by.resolve)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	filled.AvailableIn = availableIn
	filled.WorkDir = filled.Variables[domain.VarWorkdir]
	return filled, nil
}

func (a *assemblerService) fillIn(
	ctx context.Context,
	requested run,
	order domainRuntime.RunOrder,
	resolve resolveFn,
) (domainRuntime.ResolvedExecution, error) {
	isExtension, err := a.extension.is(ctx, requested)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	if isExtension {
		return a.fillInExtension(ctx, requested, order, resolve)
	}
	vars, err := variablesOf(ctx, requested, order, resolve)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	return domainRuntime.ResolvedExecution{Steps: requested.steps, Variables: vars}, nil
}

func (a *assemblerService) fillInExtension(
	ctx context.Context,
	requested run,
	order domainRuntime.RunOrder,
	resolve resolveFn,
) (domainRuntime.ResolvedExecution, error) {
	if err := a.extension.requireAccepted(ctx, requested); err != nil {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	vars, err := variablesOf(ctx, requested, order, resolve)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	filled, err := a.extension.filledIn(ctx, requested, vars)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	return filled, nil
}

func variablesOf(
	ctx context.Context,
	requested run,
	order domainRuntime.RunOrder,
	resolve resolveFn,
) (map[string]string, error) {
	vars, err := resolve(ctx, order.Namespace, requested.arrow, order.Method, requested.steps, order.Variables)
	if err != nil {
		return nil, err
	}
	vars[domain.VarRef] = cmp.Or(order.TargetRef, vars[domain.VarRef])
	return vars, nil
}

func (a *assemblerService) resolveRecorded(
	ctx context.Context,
	requested run,
	availableIn []domain.ArrowState,
	recorded domainRuntime.Execution,
) (domainRuntime.ResolvedExecution, error) {
	vars, err := assemblerinternal.RecordedVariables(requested.arrow, requested.steps, recorded.Variables)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	resolved := domainRuntime.ResolvedExecution{Steps: requested.steps, Variables: vars}
	if requested.arrow.Extends != nil {
		resolved = a.extension.recorded(ctx, requested, vars)
	}
	resolved.AvailableIn = availableIn
	resolved.WorkDir = recorded.WorkDir
	return resolved, nil
}
