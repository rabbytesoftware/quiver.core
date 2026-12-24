package assembler

import (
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
	CheckUpdate(
		ctx context.Context,
		arrow *domain.Arrow,
		userVars map[string]string,
	) error
}

type assemblerService struct {
	getArrow  GetArrowFn
	variables assemblerinternal.Variables
	vault     vault.Vault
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
		vault:     v,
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
	var o assembleOptions
	for _, apply := range opts {
		apply(&o)
	}
	arrow, err := a.getArrow(ctx, ns)
	if errors.Is(err, asynxModels.ErrNotFound) {
		return ResolvedExecution{}, fmt.Errorf("assemble: %w", apperrors.ErrNotFound)
	}
	if err != nil {
		return ResolvedExecution{}, fmt.Errorf("assemble: %w", err)
	}
	steps, availableIn, err := a.stepsOf(arrow, method)
	if err != nil {
		return ResolvedExecution{}, err
	}
	if o.recorded != nil {
		return resolveRecorded(arrow, steps, availableIn, *o.recorded)
	}
	vars, err := a.variables.Resolve(ctx, ns, arrow, method, steps, userVars)
	if err != nil {
		return ResolvedExecution{}, err
	}
	if o.targetRef != "" {
		vars[domain.VarRef] = o.targetRef
	}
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

func (a *assemblerService) stepsOf(
	arrow *domain.Arrow,
	method string,
) ([]domainStep.Step, []domain.ArrowState, error) {
	target, err := assemblerinternal.ResolveTarget(arrow, a.os)
	if err != nil {
		return nil, nil, err
	}
	return assemblerinternal.StepsForMethod(target, method)
}

func (a *assemblerService) CheckUpdate(
	ctx context.Context,
	arrow *domain.Arrow,
	userVars map[string]string,
) error {
	steps, _, err := a.stepsOf(arrow, domain.MethodUpdate)
	if err != nil {
		return err
	}
	return a.variables.Check(ctx, arrow, steps, userVars)
}
