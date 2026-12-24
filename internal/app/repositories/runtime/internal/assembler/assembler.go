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
	CheckPorts(
		ctx context.Context,
		ns domain.Namespace,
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
	arrow, err := a.find(ctx, ns)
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
	vars, err := a.variables.Resolve(ctx, ns, arrow, method, steps, userVars)
	if err != nil {
		return ResolvedExecution{}, err
	}
	var o assembleOptions
	for _, apply := range opts {
		apply(&o)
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

func (a *assemblerService) CheckPorts(
	ctx context.Context,
	ns domain.Namespace,
	userVars map[string]string,
) error {
	arrow, err := a.find(ctx, ns)
	if err != nil {
		return fmt.Errorf("check ports: %w", err)
	}
	return a.variables.CheckPorts(ctx, ns, arrow, userVars)
}

func (a *assemblerService) find(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	arrow, err := a.getArrow(ctx, ns)
	if errors.Is(err, asynxModels.ErrNotFound) {
		return nil, apperrors.ErrNotFound
	}
	return arrow, err
}
