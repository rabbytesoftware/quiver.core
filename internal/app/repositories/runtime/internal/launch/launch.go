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

const sendAttempts = 5

type Launch interface {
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
		ns domain.Namespace,
		vars map[string]string,
		targetRef string,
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
	runtimeOf func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	asm assembler.Assembler,
	runtimeOf func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
) Launch {
	return &launch{axRuntime: axRuntime, assembler: asm, runtimeOf: runtimeOf}
}

func refusedBy(
	validate func(current *domainRuntime.ArrowRuntime) error,
) assembler.AssembleOption {
	return assembler.WithRefusal(func(current *domainRuntime.ArrowRuntime, _ []domain.ArrowState, _ []domainStep.Step) error {
		return validate(current)
	})
}

func refusesExecution(
	method string,
) assembler.RefuseFn {
	return func(
		current *domainRuntime.ArrowRuntime,
		availableIn []domain.ArrowState,
		steps []domainStep.Step,
	) error {
		if runsBeside(current, availableIn) {
			return runtimecmds.BeginBeside{AvailableIn: availableIn, Steps: steps}.Validate(current)
		}
		return runtimecmds.BeginExecution{Method: method, AvailableIn: availableIn}.Validate(current)
	}
}

func runsBeside(
	current *domainRuntime.ArrowRuntime,
	availableIn []domain.ArrowState,
) bool {
	isMethodOfARunningArrow := slices.Contains(availableIn, domain.ArrowStateRunning)
	return current.StateAtRest() == domain.ArrowStateRunning || stateOf(current) == domain.ArrowStateRunning && isMethodOfARunningArrow
}

func stateOf(
	rt *domainRuntime.ArrowRuntime,
) domain.ArrowState {
	if rt == nil {
		return domain.ArrowStateAbsent
	}
	return rt.State
}

func (l *launch) BeginInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodInstall, vars, refusedBy(runtimecmds.BeginInstall{}.Validate))
	if err != nil {
		return l.answerSendError(ctx, ns, "begin install", "install", err)
	}
	_, err = l.axRuntime.Send(ctx, runtimecmds.BeginInstall{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	return l.answerSendError(ctx, ns, "begin install", "install", err)
}

func (l *launch) BeginExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, method, vars, assembler.WithRefusal(refusesExecution(method)))
	if err != nil {
		return l.answerSendError(ctx, ns, "begin execution", methodOp(method), err)
	}
	begin := runtimecmds.BeginExecution{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Method:      method,
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		AvailableIn: resolved.AvailableIn,
		WorkDir:     resolved.WorkDir,
	}
	err = l.sendBegin(ctx, begin)
	return l.answerSendError(ctx, ns, "begin execution", methodOp(method), err)
}

func (l *launch) sendBegin(
	ctx context.Context,
	begin runtimecmds.BeginExecution,
) error {
	rt, _ := l.runtimeOf(ctx, begin.Namespace)
	if runsBeside(rt, begin.AvailableIn) {
		_, err := l.axRuntime.Send(ctx, runtimecmds.BeginBeside(begin))
		return err
	}
	_, err := l.axRuntime.Send(ctx, begin)
	return err
}

func (l *launch) sendAgain(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) error {
	for range sendAttempts - 1 {
		_, err := l.axRuntime.Send(ctx, cmd)
		if !isContention(err) {
			return err
		}
	}
	_, err := l.axRuntime.Send(ctx, cmd)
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
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodUninstall, vars, refusedBy(runtimecmds.BeginUninstall{}.Validate))
	if err != nil {
		return l.answerSendError(ctx, ns, "begin uninstall", "uninstall", err)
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
	ns domain.Namespace,
	vars map[string]string,
	targetRef string,
) error {
	resolved, err := l.assembler.Assemble(
		ctx,
		ns,
		domain.MethodUpdate,
		vars,
		assembler.WithTargetRef(targetRef),
		refusedBy(runtimecmds.BeginUpdate{}.Validate),
	)
	if err != nil {
		return l.answerSendError(ctx, ns, "begin update", "update", err)
	}
	_, err = l.axRuntime.Send(ctx, runtimecmds.BeginUpdate{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	return l.answerSendError(ctx, ns, "begin update", "update", err)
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
	rt, _ := l.runtimeOf(ctx, ns)
	return apperrors.NewStateViolation(op, string(stateOf(rt)))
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
