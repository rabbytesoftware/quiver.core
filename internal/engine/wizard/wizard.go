package wizard

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/probe"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/reach"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runner"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/stopping"
)

type (
	Event      = models.Event
	EventKind  = models.EventKind
	Execution  = models.Execution
	RunRequest = models.RunRequest
	Output     = models.Output
	Passage    = models.Passage
	PathStatus = shelf.PathStatus
	FetchError = stepdownload.FetchError

	DetectRequest = models.DetectRequest
	Detection     = models.Detection
)

const (
	EventKindStepStarted   = models.EventKindStepStarted
	EventKindStepCompleted = models.EventKindStepCompleted
	EventKindStepFailed    = models.EventKindStepFailed
	EventKindPID           = models.EventKindPID
	EventKindLeft          = models.EventKindLeft
	EventKindEnded         = models.EventKindEnded
	EventKindSurface       = models.EventKindSurface
	EventKindSurfaceClosed = models.EventKindSurfaceClosed
)

var (
	ErrUnknownStepType = models.ErrUnknownStepType
	ErrShuttingDown    = models.ErrShuttingDown
	ErrVacuousProbe    = models.ErrVacuousProbe

	// ErrChecksumMismatch is what a failed fetch step's event carries when the
	// downloaded content did not match the checksum its manifest declares.
	ErrChecksumMismatch = stepdownload.ErrChecksumMismatch
)

const (
	attachPoll   = time.Second
	endPatience  = 30 * time.Second
	stepPatience = 30 * time.Second
)

type Wizard interface {
	Start(
		ctx context.Context,
		req RunRequest,
	) Execution

	Probe(
		ctx context.Context,
		req RunRequest,
	) error

	Fetch(
		ctx context.Context,
		req RunRequest,
		report func(
			progress downloadjob.Progress,
		),
	) error

	FetchSize(
		ctx context.Context,
		req RunRequest,
	) (downloadjob.Size, error)

	Shutdown(
		ctx context.Context,
	) error

	IsTaken(
		pid int,
	) bool

	IsSameProcess(
		process domainRuntime.ProcessID,
	) bool

	Attach(
		ctx context.Context,
		process domainRuntime.Process,
	) Execution

	Detect(
		ctx context.Context,
		requests []DetectRequest,
	) ([]Detection, error)

	EndProcess(
		ctx context.Context,
		process domainRuntime.Process,
	) error

	PathStatus(
		ctx context.Context,
	) (PathStatus, error)
	SetupPath(
		ctx context.Context,
	) (PathStatus, error)
}

type wizard struct {
	runner  runner.Runner
	runtime wizrt.Runtime
	shelf   shelf.Shelf
	work    shutdown.Group
	running sync.Map

	stopping stopping.Stopping
}

type options struct {
	shelf    []shelf.Option
	ticker   wizrt.Ticker
	patience time.Duration
}

type Option func(*options)

// WithSandboxHome keeps every entry the wizard exposes, and the PATH it
// reports, inside home instead of the user's real home directory.
func WithSandboxHome(
	home string,
) Option {
	return func(o *options) { o.shelf = append(o.shelf, shelf.WithSandboxHome(home)) }
}

func New(
	depExec stepdeps.Executor,
	extractMaxBytes int64,
	opts ...Option,
) (Wizard, error) {
	cfg := options{ticker: wizrt.NewTicker, patience: stepPatience}
	for _, opt := range opts {
		opt(&cfg)
	}

	rt, err := wizrt.New(cfg.ticker)
	if err != nil {
		return nil, err
	}
	sh := shelf.New(cfg.shelf...)

	steps := runner.New(rt, sh, depExec, extractMaxBytes, cfg.patience)
	return &wizard{
		runner:  steps,
		runtime: rt,
		shelf:   sh,
		work:    shutdown.NewGroup(),

		stopping: stopping.New(steps, rt),
	}, nil
}

func (w *wizard) Start(
	ctx context.Context,
	req RunRequest,
) Execution {
	exec := models.NewExecution(len(req.Steps))
	w.note(req, exec)
	run := func(ctx context.Context) { w.perform(ctx, req, exec) }
	if !w.starterOf(req)(ctx, admitted(ctx, req, run)) {
		w.finish(req, exec, domainRuntime.ExecutionOutcomeCancelled)
	}
	return exec
}

func (w *wizard) starterOf(
	req RunRequest,
) func(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) bool {
	if req.Method == domain.MethodStop {
		return w.work.Linger
	}
	return w.work.Go
}

func (w *wizard) perform(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	if req.Method == domain.MethodStop {
		w.finish(req, exec, w.stop(ctx, req, exec))
		return
	}
	w.finish(req, exec, w.runner.Run(ctx, req, w.targetOf(req.Process), exec))
}

func (w *wizard) finish(
	req RunRequest,
	exec *models.ExecutionImpl,
	outcome domainRuntime.ExecutionOutcome,
) {
	exec.Finish(outcome)
	w.running.CompareAndDelete(req.ID, exec)
}

func (w *wizard) note(
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	if req.ID == "" {
		return
	}
	w.running.Store(req.ID, exec)
}

func (w *wizard) targetOf(
	process domainRuntime.Process,
) models.Target {
	if !process.IsIdentified() {
		return nil
	}
	return reach.New(w.runtime.Program(process))
}

func (w *wizard) stop(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	found, _ := w.running.Load(req.Stops)
	stopped, _ := found.(*models.ExecutionImpl)
	return w.stopping.Stop(ctx, req, stopped, exec)
}

func admitted(
	caller context.Context,
	req RunRequest,
	run func(
		ctx context.Context,
	),
) func(
	ctx context.Context,
) {
	if EndsWithCore(req) {
		return run
	}
	return func(context.Context) { go outlive(caller, run) }
}

func EndsWithCore(
	req RunRequest,
) bool {
	return req.Beside || isOneShotMethod(req.Method) || slices.ContainsFunc(req.Steps, domainstep.OpensSurface)
}

func isOneShotMethod(
	method string,
) bool {
	switch method {
	case domain.MethodInstall, domain.MethodUninstall, domain.MethodUpdate, domain.MethodStop:
		return true
	default:
		return false
	}
}

func outlive(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	run(ctx)
}

func (w *wizard) Probe(
	ctx context.Context,
	req RunRequest,
) error {
	if err := probe.Check(req); err != nil {
		return err
	}

	answer := make(chan error, 1)
	started := w.work.Go(ctx, func(ctx context.Context) {
		answer <- probe.Probe(ctx, req, w.runner.Execute)
	})
	if !started {
		return ErrShuttingDown
	}
	return <-answer
}

func (w *wizard) Fetch(
	ctx context.Context,
	req RunRequest,
	report func(
		progress downloadjob.Progress,
	),
) error {
	return stepdownload.FetchAhead(ctx, fetchRequest(req), req.Steps, report)
}

func (w *wizard) FetchSize(
	ctx context.Context,
	req RunRequest,
) (downloadjob.Size, error) {
	return stepdownload.SizeAhead(ctx, fetchRequest(req), req.Steps)
}

func fetchRequest(
	req RunRequest,
) wizstep.Request {
	return wizstep.Request{
		NSKey:   req.Namespace.String(),
		WorkDir: req.WorkDir,
		Vars:    req.Variables,
		OSArch:  domain.CurrentOS(),
		Holding: req.Holding,
	}
}

// Plan returns the steps a run of method executes for arrow on os: steps, plus
// the ones the wizard adds to expose the target's entries on install and update
// and to remove them first on uninstall.
func Plan(
	method string,
	arrow *domain.Arrow,
	os domain.OS,
	steps []domainstep.Step,
) []domainstep.Step {
	return stepexpose.Plan(method, arrow.Targets[os].Expose, arrow.Media.Icon, steps)
}

func (w *wizard) IsTaken(
	pid int,
) bool {
	return w.runtime.IsTaken(pid)
}

func (w *wizard) IsSameProcess(
	process domainRuntime.ProcessID,
) bool {
	return w.runtime.IsRunning(process)
}

func (w *wizard) EndProcess(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	return w.runtime.End(ctx, process, endPatience)
}

func (w *wizard) Attach(
	ctx context.Context,
	process domainRuntime.Process,
) Execution {
	exec := models.NewExecution(1)
	program := w.runtime.Program(process)
	if !w.work.Go(ctx, func(ctx context.Context) { follow(ctx, program, exec) }) {
		exec.Release()
	}
	return exec
}

func follow(
	ctx context.Context,
	program wizrt.Program,
	exec *models.ExecutionImpl,
) {
	moved := func(process domainRuntime.Process) {
		exec.Emit(Event{Kind: EventKindPID, Process: process})
	}
	if !program.Follow(ctx, attachPoll, moved) {
		exec.Release()
		return
	}
	if left := program.Present(); len(left) > 0 {
		exec.Emit(Event{Kind: EventKindLeft, Left: left})
	}
	exec.Finish(domainRuntime.ExecutionOutcomeUnknown)
}

func (w *wizard) Detect(
	ctx context.Context,
	requests []DetectRequest,
) ([]Detection, error) {
	if len(requests) == 0 {
		return nil, nil
	}
	running, err := w.runtime.Running(ctx)
	if err != nil {
		return nil, fmt.Errorf("wizard: detect: %w", err)
	}

	var found []Detection
	for _, request := range requests {
		found = w.appendDetection(ctx, found, running, request)
	}
	return found, nil
}

func (w *wizard) appendDetection(
	ctx context.Context,
	found []Detection,
	running []wizrt.Entry,
	request DetectRequest,
) []Detection {
	program, ok := sighting.Sighting(running, w.shelf.Programs(ctx, request.WorkDir, request.Desktop))
	if !ok {
		return found
	}
	return append(found, Detection{Namespace: request.Namespace, Process: domainRuntime.Process{
		Family: domainRuntime.Family{ProcessID: program.ProcessID, Own: w.shelf.Own(ctx, request.WorkDir)},
	}})
}

func (w *wizard) PathStatus(
	ctx context.Context,
) (PathStatus, error) {
	return w.shelf.PathStatus(ctx)
}

func (w *wizard) SetupPath(
	ctx context.Context,
) (PathStatus, error) {
	return w.shelf.SetupPath(ctx)
}

func (w *wizard) Shutdown(
	ctx context.Context,
) error {
	return w.work.Stop(ctx)
}
