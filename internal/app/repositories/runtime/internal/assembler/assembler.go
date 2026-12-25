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
	getArrow  GetArrowFn
	variables assemblerinternal.Variables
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
) Assembler {
	return &assemblerService{
		getArrow:  getArrow,
		variables: assemblerinternal.NewVariables(getDepArrow, axRuntime, v, nb, surfaces, os),
		os:        os,
	}
}

func (a *assemblerService) Assemble(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (domainRuntime.ResolvedExecution, error) {
	return a.resolved(ctx, order, a.variables.Resolve)
}

func (a *assemblerService) Preview(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (domainRuntime.ResolvedExecution, error) {
	return a.resolved(ctx, order, a.variables.Preview)
}

func (a *assemblerService) resolved(
	ctx context.Context,
	order domainRuntime.RunOrder,
	resolve resolveFn,
) (domainRuntime.ResolvedExecution, error) {
	arrow, err := a.getArrow.ManifestOf(ctx, order)
	if errors.Is(err, asynxModels.ErrNotFound) {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", apperrors.ErrNotFound)
	}
	if err != nil {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	if _, err := assemblerinternal.ResolveTarget(arrow, a.os); err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(arrow, a.os, order.Method)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	if order.Recorded != nil {
		return resolveRecorded(arrow, steps, availableIn, *order.Recorded)
	}
	vars, err := resolve(ctx, order.Namespace, arrow, order.Method, steps, order.Variables)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	vars[domain.VarRef] = cmp.Or(order.TargetRef, vars[domain.VarRef])
	return domainRuntime.ResolvedExecution{
		Steps:       steps,
		Variables:   vars,
		AvailableIn: availableIn,
		WorkDir:     vars[domain.VarWorkdir],
	}, nil
}

func resolveRecorded(
	arrow *domain.Arrow,
	steps []domainStep.Step,
	availableIn []domain.ArrowState,
	run domainRuntime.Execution,
) (domainRuntime.ResolvedExecution, error) {
	vars, err := assemblerinternal.RecordedVariables(arrow, steps, run.Variables)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	return domainRuntime.ResolvedExecution{Steps: steps, Variables: vars, AvailableIn: availableIn, WorkDir: run.WorkDir}, nil
}
