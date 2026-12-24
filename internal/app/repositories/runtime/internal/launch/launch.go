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

const (
	sendAttempts = 5
	quitTitle    = "Quit"
)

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
	runtimeOf func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error)
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	asm assembler.Assembler,
	runtimeOf func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error),
) Launch {
	return &launch{axRuntime: axRuntime, assembler: asm, runtimeOf: runtimeOf}
}

func (l *launch) BeginInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodInstall, vars)
	if err != nil {
		return fmt.Errorf("begin install: %w", err)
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
	resolved, err := l.assembler.Assemble(ctx, ns, method, vars)
	if err != nil {
		return fmt.Errorf("begin execution: %w", err)
	}
	if l.goesBeside(ctx, ns, resolved.AvailableIn) {
		return l.beginSide(ctx, ns, method, resolved)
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

func (l *launch) goesBeside(
	ctx context.Context,
	ns domain.Namespace,
	availableIn []domain.ArrowState,
) bool {
	if !slices.Contains(availableIn, domain.ArrowStateRunning) {
		return false
	}
	rt, err := l.runtimeOf(ctx, ns)
	return err == nil && rt != nil && rt.State == domain.ArrowStateRunning
}

func (l *launch) beginSide(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	resolved assembler.ResolvedExecution,
) error {
	err := l.sendAgain(ctx, runtimecmds.BeginSide{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Method:      method,
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	return l.answerSendError(ctx, ns, "begin side", methodOp(method), err)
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
	steps, err := l.stopSteps(ctx, ns, resolved.Steps)
	if err != nil {
		return fmt.Errorf("begin stop: %w", err)
	}
	err = l.sendAgain(ctx, runtimecmds.BeginStop{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       steps,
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

func (l *launch) stopSteps(
	ctx context.Context,
	ns domain.Namespace,
	declared []domainStep.Step,
) ([]domainStep.Step, error) {
	if len(declared) > 0 {
		return declared, nil
	}
	rt, err := l.runtimeOf(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("read the arrow's process: %w", err)
	}
	if rt == nil || rt.Process == nil {
		return nil, nil
	}
	return []domainStep.Step{domainStep.NewSignalStep(quitTitle, domainStep.SignalKindGraceful, "", true)}, nil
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
	ns domain.Namespace,
	vars map[string]string,
	targetRef string,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodUpdate, vars, assembler.WithTargetRef(targetRef))
	if err != nil {
		return fmt.Errorf("begin update: %w", err)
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
	if errors.Is(err, apperrors.ErrMethodRunning) {
		return fmt.Errorf("%s: %w", stage, err)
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
	rt, err := l.runtimeOf(ctx, ns)
	if err != nil || rt == nil {
		return apperrors.NewStateViolation(op, string(domain.ArrowStateAbsent))
	}
	return apperrors.NewStateViolation(op, string(rt.State))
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
