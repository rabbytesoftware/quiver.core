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
		ns domain.Namespace,
		method string,
		userVars map[string]string,
		opts ...AssembleOption,
	) (ResolvedExecution, error)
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
	if options.recorded != nil {
		return resolveRecorded(arrow, steps, availableIn, *options.recorded)
	}
	resolve := options.resolverOf(a.variables)
	vars, err := resolve(ctx, ns, arrow, method, steps, userVars)
	if err != nil {
		return ResolvedExecution{}, err
	}
	vars[domain.VarRef] = cmp.Or(options.targetRef, vars[domain.VarRef])
	return ResolvedExecution{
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
) (ResolvedExecution, error) {
	vars, err := assemblerinternal.RecordedVariables(arrow, steps, run.Variables)
	if err != nil {
		return ResolvedExecution{}, err
	}
	return ResolvedExecution{Steps: steps, Variables: vars, AvailableIn: availableIn, WorkDir: run.WorkDir}, nil
}
