package runner

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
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
	patience time.Duration
}

func New(
	rt wizrt.Runtime,
	sh shelf.Shelf,
	depExec stepdeps.Executor,
	extractMaxBytes int64,
	patience time.Duration,
) Runner {
	r := &runner{
		dispatch: make(map[domainstep.StepType]dispatchFn),
		shelf:    sh,
		exposer:  stepexpose.NewHandler(sh),
		patience: patience,
	}

	adapt(r.dispatch, domainstep.StepTypeRun, steprun.NewHandler(rt))
	adapt(r.dispatch, domainstep.StepTypeFetch, stepdownload.NewHandler())
	adapt(r.dispatch, domainstep.StepTypeSignal, stepsignal.NewHandler())
	adapt(r.dispatch, domainstep.StepTypeDependencies, stepdeps.NewHandler(depExec))
	adapt(r.dispatch, domainstep.StepTypeExtract, stepextract.NewHandler(extractMaxBytes))
	adapt(r.dispatch, domainstep.StepTypePortable, stepportable.NewHandler(extractMaxBytes))
	adapt(r.dispatch, domainstep.StepTypeUnexpose, wizstep.Handler[domainstep.UnexposeStep](r.exposer))
	adapt(r.dispatch, naming.StepTypeYield, stepexpose.NewYieldHandler(sh))
	adapt(r.dispatch, naming.StepTypeRegain, stepexpose.NewRegainHandler(sh))
	adapt(r.dispatch, naming.StepTypeSettle, stepexpose.NewSettleHandler(sh))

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
	return r.execute(ctx, r.stepRequest(req, nil, emit), s)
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
	sr.Own = r.shelf.Own(ctx, sr.WorkDir)
	if err := r.provisionApp(ctx, &sr, s); err != nil {
		return err
	}
	return fn(ctx, sr, s)
}

func (r *runner) stepRequest(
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
		Holding: req.Holding,
		Emit:    emit,
		Placed: func(ctx context.Context) []string {
			return r.shelf.Expected(ctx, req.WorkDir, desktopOf(req.Steps))
		},
		Patience: r.patienceOf(req.Method),
	}
}

func (r *runner) patienceOf(
	method string,
) time.Duration {
	if method == domain.MethodExecute {
		return 0
	}
	return r.patience
}

func desktopOf(
	steps []domainstep.Step,
) []domain.ExposeEntry {
	var entries []domain.ExposeEntry
	for _, s := range steps {
		expose, isExpose := s.(domainstep.ExposeStep)
		if !isExpose || expose.Kind != string(domain.ExposeKindDesktop) {
			continue
		}
		entries = append(entries, domain.ExposeEntry{Name: expose.Name, Path: expose.Path})
	}
	return entries
}

func (r *runner) provisionApp(
	ctx context.Context,
	sr *wizstep.Request,
	s domainstep.Step,
) error {
	run, ok := s.(domainstep.RunStep)
	if !ok || slices.Contains(run.AsWritten, domain.VarArrowApp) || !strings.Contains(run.Command.Resolve(sr.OSArch.String()), "${"+domain.VarArrowApp+"}") {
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

func adapt[S domainstep.Step](
	dispatch map[domainstep.StepType]dispatchFn,
	t domainstep.StepType,
	h wizstep.Handler[S],
) {
	dispatch[t] = adapted[S]{handler: h}.execute
}
