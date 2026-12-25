package wizard

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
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

	DetectRequest    = models.DetectRequest
	Detection        = models.Detection
	RecogniseRequest = models.RecogniseRequest
	Recognition      = models.Recognition
)

const (
	EventKindStepStarted   = models.EventKindStepStarted
	EventKindStepCompleted = models.EventKindStepCompleted
	EventKindStepFailed    = models.EventKindStepFailed
	EventKindPID           = models.EventKindPID
	EventKindLeft          = models.EventKindLeft
	EventKindUnended       = models.EventKindUnended
	EventKindEnded         = models.EventKindEnded
	EventKindSurface       = models.EventKindSurface
	EventKindSurfaceClosed = models.EventKindSurfaceClosed
)

const (
	RecognitionArrow    = models.RecognitionArrow
	RecognitionNobody   = models.RecognitionNobody
	RecognitionStranger = models.RecognitionStranger
)

var (
	ErrUnknownStepType = models.ErrUnknownStepType
	ErrShuttingDown    = models.ErrShuttingDown
	ErrVacuousProbe    = models.ErrVacuousProbe
	ErrNotRecognised   = stopping.ErrNotRecognised

	// ErrChecksumMismatch is what a failed fetch step's event carries when the
	// downloaded content did not match the checksum its manifest declares.
	ErrChecksumMismatch = stepdownload.ErrChecksumMismatch
	ErrNameTaken        = shelf.ErrNameTaken

	ErrNoApp = shelf.ErrNoApp
)

const (
	endPatience  = 30 * time.Second
	stepPatience = 30 * time.Second
	attachPoll   = time.Second
	rounding     = 2 * time.Second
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
		report func(progress downloadjob.Progress),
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

	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process

	Recognise(
		ctx context.Context,
		request RecogniseRequest,
	) (domainRuntime.Process, Recognition)

	Successor(
		ctx context.Context,
		process domainRuntime.Process,
	) (domainRuntime.Process, bool)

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

	HasApp(
		ctx context.Context,
		workdir string,
	) (bool, error)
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

	steps := runner.New(rt, sh, sh, depExec, extractMaxBytes, cfg.patience)
	w := &wizard{
		runner:  steps,
		runtime: rt,
		shelf:   sh,
		work:    shutdown.NewGroup(),
	}
	w.stopping = stopping.New(steps, rt, w.Recognise)
	return w, nil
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

func (w *wizard) Living(
	process domainRuntime.Process,
) *domainRuntime.Process {
	return w.runtime.Living(process)
}

func (w *wizard) Recognise(
	ctx context.Context,
	request RecogniseRequest,
) (domainRuntime.Process, Recognition) {
	if request.PID == os.Getpid() {
		return domainRuntime.Process{}, RecognitionNobody
	}
	began, err := w.runtime.BeganAt(request.PID)
	if errors.Is(err, wizrt.ErrNobody) {
		return domainRuntime.Process{}, RecognitionNobody
	}
	isTimeKnown := err == nil && !request.Before.IsZero()
	if !isTimeKnown {
		return domainRuntime.Process{}, RecognitionStranger
	}

	process, isOwn := w.ownProgram(ctx, request)
	isLater := began.After(request.Before.Add(rounding))
	if isOwn && !isLater {
		return process, RecognitionArrow
	}
	if !isOwn && w.isTakenLater(request) {
		return domainRuntime.Process{}, RecognitionNobody
	}
	return domainRuntime.Process{}, RecognitionStranger
}

func (w *wizard) isTakenLater(
	request RecogniseRequest,
) bool {
	since, err := w.runtime.TakenSince(request.PID)
	return err == nil && since.After(request.Before.Add(rounding))
}

func (w *wizard) ownProgram(
	ctx context.Context,
	request RecogniseRequest,
) (domainRuntime.Process, bool) {
	found, err := w.runtime.Identify(request.PID)
	if err != nil || request.WorkDir == "" {
		return domainRuntime.Process{}, false
	}
	own := w.shelf.Own(ctx, request.WorkDir)
	program := w.runtime.Program(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: found, Own: own}})
	program.Look()
	left := program.Left()
	if left == nil || !sighting.Belongs(program.Rest(), w.runtime.PlacesOf, own) {
		return domainRuntime.Process{}, false
	}
	return *left, true
}

func (w *wizard) Successor(
	ctx context.Context,
	process domainRuntime.Process,
) (domainRuntime.Process, bool) {
	later, err := w.runtime.Successors(process)
	if err != nil {
		slog.WarnContext(ctx, "wizard: who goes on for a process can't be read", "pid", process.PID, "err", err)
		return domainRuntime.Process{}, false
	}
	isAnothers := w.runtime.IsTaken(process.Group)
	if isAnothers || !sighting.Belongs(later, w.runtime.PlacesOf, process.Own) {
		return domainRuntime.Process{}, false
	}

	process.First, process.ProcessID = process.FirstOne(), sighting.Oldest(later).ProcessID
	program := w.runtime.Program(process)
	program.Look()
	left := program.Left()
	if left == nil {
		return domainRuntime.Process{}, false
	}
	return *left, true
}

func (w *wizard) Attach(
	ctx context.Context,
	process domainRuntime.Process,
) Execution {
	exec := models.NewExecution(1)
	program := w.runtime.Program(process)
	if !w.work.Go(ctx, func(
		ctx context.Context,
	) {
		follow(ctx, program, exec)
	}) {
		exec.Release()
	}
	return exec
}

func follow(
	ctx context.Context,
	program wizrt.Program,
	exec *models.ExecutionImpl,
) {
	moved := func(
		process domainRuntime.Process,
	) {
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

func (w *wizard) EndProcess(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	return w.runtime.End(ctx, process, endPatience)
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
