package launch

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const stopAttempts = 5

type Launch interface {
	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	BeginInstall(
		ctx context.Context,
		order domainRuntime.RunOrder,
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
	BeginUpdate(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	Reassemble(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) ([]domainStep.Step, error)
}

type launch struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	assembler assembler.Assembler
	state     func(ctx context.Context, ns domain.Namespace) (domain.ArrowState, error)
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	asm assembler.Assembler,
	state func(ctx context.Context, ns domain.Namespace) (domain.ArrowState, error),
) Launch {
	return &launch{axRuntime: axRuntime, assembler: asm, state: state}
}

func (l *launch) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	op := methodOp(order.Method)
	state, err := l.state(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("prepare %s: %w", op, err)
	}
	if !slices.Contains(statesBefore(order.Method), state) {
		return apperrors.NewStateViolation(op, string(state))
	}
	if _, err := l.assemble(ctx, order, assembler.ClaimingNothing()); err != nil {
		return fmt.Errorf("prepare %s: %w", op, err)
	}
	return nil
}

func statesBefore(
	method string,
) []domain.ArrowState {
	if method == domain.MethodInstall {
		return []domain.ArrowState{domain.ArrowStateAbsent, domain.ArrowStateRemoved}
	}
	return []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateRunning}
}

func (l *launch) assemble(
	ctx context.Context,
	order domainRuntime.RunOrder,
	opts ...assembler.AssembleOption,
) (assembler.ResolvedExecution, error) {
	opts = append(opts, assembler.WithManifest(order.Manifest), assembler.WithTargetRef(order.TargetRef))
	return l.assembler.Assemble(ctx, order.Namespace, order.Method, order.Variables, opts...)
}

func (l *launch) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	resolved, err := l.assemble(ctx, order)
	if err != nil {
		return fmt.Errorf("begin install: %w", err)
	}
	_, err = l.axRuntime.Send(ctx, runtimecmds.BeginInstall{
		Namespace:   order.Namespace,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
		JobID:       order.JobID,
		Holding:     order.Holding,
	})
	return l.answerSendError(ctx, order.Namespace, "begin install", "install", err)
}

func (l *launch) BeginExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, method, vars)
	if err != nil {
		return fmt.Errorf("begin execution: %w", err)
	}
	_, err = l.axRuntime.Send(ctx, runtimecmds.BeginExecution{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Method:      method,
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		AvailableIn: resolved.AvailableIn,
		WorkDir:     resolved.WorkDir,
	})
	return l.answerSendError(ctx, ns, "begin execution", methodOp(method), err)
}

func (l *launch) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodStop, nil)
	if errors.Is(err, apperrors.ErrMethodNotFound) {
		resolved, err = assembler.ResolvedExecution{}, nil
	}
	if err != nil {
		return fmt.Errorf("begin stop: %w", err)
	}
	err = l.sendStop(ctx, runtimecmds.BeginStop{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	if errors.Is(err, asynxModels.ErrValidation) {
		return l.stateViolation(ctx, "stop", ns)
	}
	if errors.Is(err, asynxModels.ErrPipelineFailed) {
		return apperrors.ErrStateViolation
	}
	return err
}

func (l *launch) sendStop(
	ctx context.Context,
	cmd runtimecmds.BeginStop,
) error {
	_, err := l.axRuntime.Send(ctx, cmd)
	for retry := 1; retry < stopAttempts && isContention(err); retry++ {
		_, err = l.axRuntime.Send(ctx, cmd)
	}
	return err
}

func isContention(
	err error,
) bool {
	return errors.Is(err, asynxModels.ErrPipelineFailed) && !errors.Is(err, asynxModels.ErrValidation)
}

func (l *launch) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodUninstall, vars)
	if err != nil {
		return fmt.Errorf("begin uninstall: %w", err)
	}
	_, err = l.axRuntime.Send(ctx, runtimecmds.BeginUninstall{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	return l.answerSendError(ctx, ns, "begin uninstall", "uninstall", err)
}

func (l *launch) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	resolved, err := l.assemble(ctx, order)
	if err != nil {
		return fmt.Errorf("begin update: %w", err)
	}
	_, err = l.axRuntime.Send(ctx, runtimecmds.BeginUpdate{
		Namespace:   order.Namespace,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
		JobID:       order.JobID,
		Holding:     order.Holding,
	})
	return l.answerSendError(ctx, order.Namespace, "begin update", "update", err)
}

func (l *launch) Reassemble(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) ([]domainStep.Step, error) {
	var opts []assembler.AssembleOption
	if method == domain.MethodUpdate {
		opts = append(opts, assembler.WithTargetRef(vars[domain.VarRef]))
	}
	resolved, err := l.assembler.Assemble(ctx, ns, method, answersOf(vars), opts...)
	if err != nil {
		return nil, fmt.Errorf("reassemble %s: %w", method, err)
	}
	return resolved.Steps, nil
}

func answersOf(
	vars map[string]string,
) map[string]string {
	answers := make(map[string]string, len(vars))
	maps.Copy(answers, vars)
	maps.DeleteFunc(answers, func(name, _ string) bool {
		return domain.IsReservedVariable(name) || strings.Contains(name, domain.NamespaceSeparator)
	})
	return answers
}

func (l *launch) answerSendError(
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
		return l.stateViolation(ctx, op, ns)
	}
	return fmt.Errorf("%s: %w", stage, err)
}

func (l *launch) stateViolation(
	ctx context.Context,
	op string,
	ns domain.Namespace,
) error {
	state, _ := l.state(ctx, ns)
	return apperrors.NewStateViolation(op, string(state))
}

func methodOp(
	method string,
) string {
	op := strings.TrimPrefix(method, "_")
	if op == "execute" {
		return "run"
	}
	return op
}
