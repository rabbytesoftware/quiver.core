package runner

import (
	"context"
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
	stepextract "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/extract"
	stepportable "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/portable"
	steprun "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/run"
	stepsignal "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/signal"
)

type Runner interface {
	Run(
		ctx context.Context,
		req models.RunRequest,
		target models.Target,
		exec *models.ExecutionImpl,
	) domainRuntime.ExecutionOutcome
	Execute(
		ctx context.Context,
		req models.RunRequest,
		s domainstep.Step,
		emit func(models.Event),
	) error
}

type runner struct {
	dispatch map[domainstep.StepType]dispatchFn
	shelf    shelf.Shelf
	exposer  stepexpose.Handler
}

func New(
	rt wizrt.Runtime,
	sh shelf.Shelf,
	depExec stepdeps.Executor,
	extractMaxBytes int64,
) Runner {
	r := &runner{
		dispatch: make(map[domainstep.StepType]dispatchFn),
		shelf:    sh,
		exposer:  stepexpose.NewHandler(sh),
	}

	adapt(r.dispatch, domainstep.StepTypeRun, steprun.NewHandler(rt))
	adapt(r.dispatch, domainstep.StepTypeFetch, stepdownload.NewHandler())
	adapt(r.dispatch, domainstep.StepTypeSignal, stepsignal.NewHandler())
	adapt(r.dispatch, domainstep.StepTypeDependencies, stepdeps.NewHandler(depExec))
	adapt(r.dispatch, domainstep.StepTypeExtract, stepextract.NewHandler(extractMaxBytes))
	adapt(r.dispatch, domainstep.StepTypePortable, stepportable.NewHandler(extractMaxBytes))
	adapt(r.dispatch, domainstep.StepTypeUnexpose, wizstep.Handler[domainstep.UnexposeStep](r.exposer))

	return r
}

func (r *runner) Run(
	ctx context.Context,
	req models.RunRequest,
	target models.Target,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	run := &run{runner: r, req: req, target: target, exec: exec}
	return run.steps(ctx)
}

func (r *runner) Execute(
	ctx context.Context,
	req models.RunRequest,
	s domainstep.Step,
	emit func(models.Event),
) error {
	return r.execute(ctx, stepRequest(req, nil, emit), s)
}

func (r *runner) execute(
	ctx context.Context,
	sr wizstep.Request,
	s domainstep.Step,
) error {
	fn, ok := r.dispatch[s.Type()]
	if !ok {
		return models.ErrUnknownStepType
	}
	if err := r.provisionApp(ctx, &sr, s); err != nil {
		return err
	}
	return fn(ctx, sr, s)
}

func (r *runner) provisionApp(
	ctx context.Context,
	sr *wizstep.Request,
	s domainstep.Step,
) error {
	run, ok := s.(domainstep.RunStep)
	if !ok || !strings.Contains(run.Command.Resolve(sr.OSArch.String()), "${"+domain.VarArrowApp+"}") {
		return nil
	}
	app, err := r.shelf.AppEntry(ctx, sr.WorkDir)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	vars := make(map[string]string, len(sr.Vars)+1)
	for k, v := range sr.Vars {
		vars[k] = v
	}
	vars[domain.VarArrowApp] = app
	sr.Vars = vars
	return nil
}

func stepRequest(
	req models.RunRequest,
	target models.Target,
	emit func(
		models.Event,
	),
) wizstep.Request {
	return wizstep.Request{
		NSKey:   req.Namespace.String(),
		WorkDir: req.WorkDir,
		Vars:    req.Variables,
		OSArch:  domain.CurrentOS(),
		Target:  target,
		Output:  req.Output.File,
		Emit:    emit,
	}
}

func adapt[S domainstep.Step](
	dispatch map[domainstep.StepType]dispatchFn,
	t domainstep.StepType,
	h wizstep.Handler[S],
) {
	dispatch[t] = adapted[S]{handler: h}.execute
}
