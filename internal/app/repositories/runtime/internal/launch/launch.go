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
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const sendAttempts = 5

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
	CheckExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	BeginService(
		ctx context.Context,
		ns domain.Namespace,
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
	runtimeOf func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	turns turn.Turn[domain.Namespace]
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	asm assembler.Assembler,
	runtimeOf func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
) Launch {
	return &launch{axRuntime: axRuntime, assembler: asm, runtimeOf: runtimeOf, turns: turn.New[domain.Namespace]()}
}

func (l *launch) inTurn(
	ctx context.Context,
	ns domain.Namespace,
	stage string,
	begin func() error,
) error {
	done, err := l.turns.Take(ctx, ns)
	if err != nil {
		return fmt.Errorf("%s: %w", stage, err)
	}
	defer done()
	return begin()
}

func (l *launch) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return l.inTurn(ctx, order.Namespace, "prepare "+methodOp(order.Method), func() error { return l.prepare(ctx, order) })
}

func (l *launch) prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	op := methodOp(order.Method)
	state, err := l.state(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("prepare %s: %w", op, err)
	}
	if !state.CanBegin(order.Method) {
		return apperrors.NewStateViolation(op, string(state))
	}
	if _, err := l.assemble(ctx, order, assembler.ClaimingNothing()); err != nil {
		return fmt.Errorf("prepare %s: %w", op, err)
	}
	return nil
}

func (l *launch) state(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	rt, err := l.runtimeOf(ctx, ns)
	if err != nil || rt == nil {
		return domain.ArrowStateAbsent, err
	}
	return rt.State, nil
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
	return l.inTurn(ctx, order.Namespace, "begin install", func() error { return l.install(ctx, order) })
}

func (l *launch) install(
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
	return l.inTurn(ctx, ns, "begin execution", func() error { return l.execute(ctx, ns, method, vars) })
}

func (l *launch) execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	run, err := l.execution(ctx, ns, method, vars)
	if err != nil {
		return fmt.Errorf("begin execution: %w", err)
	}
	if l.goesBeside(ctx, ns, run.AvailableIn) {
		return l.beginSide(ctx, run)
	}
	_, err = l.axRuntime.Send(ctx, run)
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
	run runtimecmds.BeginExecution,
) error {
	err := l.sendAgain(ctx, side.Begin{
		Namespace:   run.Namespace,
		ExecutionID: run.ExecutionID,
		Method:      run.Method,
		Steps:       run.Steps,
		Variables:   run.Variables,
		WorkDir:     run.WorkDir,
		Ports:       run.Ports,
	})
	return l.answerSendError(ctx, run.Namespace, "begin side", methodOp(run.Method), err)
}

func (l *launch) CheckExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	return l.inTurn(ctx, ns, "check execution", func() error { return l.checkExecution(ctx, ns, method, vars) })
}

func (l *launch) checkExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	_, err := l.assembler.Assemble(ctx, ns, method, vars)
	if err != nil {
		return fmt.Errorf("check execution: %w", err)
	}
	return nil
}

func (l *launch) BeginService(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.inTurn(ctx, ns, "begin service", func() error { return l.serve(ctx, ns) })
}

func (l *launch) serve(
	ctx context.Context,
	ns domain.Namespace,
) error {
	run, err := l.execution(ctx, ns, domain.MethodExecute, nil)
	if err != nil {
		return fmt.Errorf("begin service: %w", err)
	}
	run.Service = true
	_, err = l.axRuntime.Send(ctx, run)
	return l.answerSendError(ctx, ns, "begin service", methodOp(domain.MethodExecute), err)
}

func (l *launch) execution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) (runtimecmds.BeginExecution, error) {
	resolved, err := l.assembler.Assemble(ctx, ns, method, vars)
	if err != nil {
		return runtimecmds.BeginExecution{}, err
	}
	return runtimecmds.BeginExecution{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Method:      method,
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		AvailableIn: resolved.AvailableIn,
		WorkDir:     resolved.WorkDir,
		Ports:       resolved.Opens,
	}, nil
}

func (l *launch) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.inTurn(ctx, ns, "begin stop", func() error { return l.stop(ctx, ns) })
}

func (l *launch) stop(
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
	err = l.sendAgain(ctx, stop.Begin{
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
	return l.inTurn(ctx, ns, "begin uninstall", func() error { return l.uninstall(ctx, ns, vars) })
}

func (l *launch) uninstall(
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
	return l.inTurn(ctx, order.Namespace, "begin update", func() error { return l.update(ctx, order) })
}

func (l *launch) update(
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
