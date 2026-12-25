package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Wizard struct {
	StartFn    func(ctx context.Context, req wizard.RunRequest) wizard.Execution
	ProbeFn    func(ctx context.Context, req wizard.RunRequest) error
	ShutdownFn func(ctx context.Context) error
	IsTakenFn  func(
		pid int,
	) bool
	PathStatusFn func(ctx context.Context) (wizard.PathStatus, error)
	SetupPathFn  func(ctx context.Context) (wizard.PathStatus, error)
	IsSameFn     func(
		process domainRuntime.ProcessID,
	) bool
	LivingFn func(
		process domainRuntime.Process,
	) *domainRuntime.Process
	RecogniseFn func(
		ctx context.Context,
		request wizard.RecogniseRequest,
	) (domainRuntime.Process, wizard.Recognition)
	SuccessorFn func(
		ctx context.Context,
		process domainRuntime.Process,
	) (domainRuntime.Process, bool)
	AttachFn func(
		ctx context.Context,
		process domainRuntime.Process,
	) wizard.Execution
	DetectFn func(
		ctx context.Context,
		requests []wizard.DetectRequest,
	) ([]wizard.Detection, error)
	EndProcessFn func(
		ctx context.Context,
		process domainRuntime.Process,
	) error
	HasAppFn func(
		ctx context.Context,
		workdir string,
	) (bool, error)
	FetchFn func(
		ctx context.Context,
		req wizard.RunRequest,
		report func(
			progress downloadjob.Progress,
		),
	) error
	FetchSizeFn func(
		ctx context.Context,
		req wizard.RunRequest,
	) (downloadjob.Size, error)
	BlockStart chan struct{}
}

func (m *Wizard) Start(
	ctx context.Context,
	req wizard.RunRequest,
) wizard.Execution {
	if m.BlockStart != nil {
		<-m.BlockStart
	}
	if m.StartFn != nil {
		return m.StartFn(ctx, req)
	}
	return NewDoneExecution(domainRuntime.ExecutionOutcomeSuccess)
}

// Probe reports a successful detection unless ProbeFn says otherwise, matching
// the rest of this double's "succeeds by default" shape.
func (m *Wizard) Probe(
	ctx context.Context,
	req wizard.RunRequest,
) error {
	if m.ProbeFn != nil {
		return m.ProbeFn(ctx, req)
	}
	return nil
}

func (m *Wizard) Shutdown(ctx context.Context) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}

func (m *Wizard) IsTaken(
	pid int,
) bool {
	if m.IsTakenFn != nil {
		return m.IsTakenFn(pid)
	}
	return false
}

func (m *Wizard) IsSameProcess(
	process domainRuntime.ProcessID,
) bool {
	if m.IsSameFn != nil {
		return m.IsSameFn(process)
	}
	return false
}

func (m *Wizard) Living(
	process domainRuntime.Process,
) *domainRuntime.Process {
	if m.LivingFn != nil {
		return m.LivingFn(process)
	}
	if m.IsSameProcess(process.ProcessID) {
		return &process
	}
	return nil
}

func (m *Wizard) Recognise(
	ctx context.Context,
	request wizard.RecogniseRequest,
) (domainRuntime.Process, wizard.Recognition) {
	if m.RecogniseFn != nil {
		return m.RecogniseFn(ctx, request)
	}
	return domainRuntime.Process{}, wizard.RecognitionStranger
}

func (m *Wizard) Successor(
	ctx context.Context,
	process domainRuntime.Process,
) (domainRuntime.Process, bool) {
	if m.SuccessorFn != nil {
		return m.SuccessorFn(ctx, process)
	}
	return domainRuntime.Process{}, false
}

func (m *Wizard) Attach(
	ctx context.Context,
	process domainRuntime.Process,
) wizard.Execution {
	if m.AttachFn != nil {
		return m.AttachFn(ctx, process)
	}
	return NewDoneExecution(domainRuntime.ExecutionOutcomeUnknown)
}

func (m *Wizard) Detect(
	ctx context.Context,
	requests []wizard.DetectRequest,
) ([]wizard.Detection, error) {
	if m.DetectFn != nil {
		return m.DetectFn(ctx, requests)
	}
	return nil, nil
}

func (m *Wizard) EndProcess(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	if m.EndProcessFn != nil {
		return m.EndProcessFn(ctx, process)
	}
	return nil
}

func (m *Wizard) PathStatus(
	ctx context.Context,
) (wizard.PathStatus, error) {
	if m.PathStatusFn != nil {
		return m.PathStatusFn(ctx)
	}
	return wizard.PathStatus{}, nil
}

func (m *Wizard) SetupPath(
	ctx context.Context,
) (wizard.PathStatus, error) {
	if m.SetupPathFn != nil {
		return m.SetupPathFn(ctx)
	}
	return wizard.PathStatus{}, nil
}

func (m *Wizard) HasApp(
	ctx context.Context,
	workdir string,
) (bool, error) {
	if m.HasAppFn != nil {
		return m.HasAppFn(ctx, workdir)
	}
	return false, nil
}

func (m *Wizard) Fetch(
	ctx context.Context,
	req wizard.RunRequest,
	report func(progress downloadjob.Progress),
) error {
	if m.FetchFn != nil {
		return m.FetchFn(ctx, req, report)
	}
	return nil
}

func (m *Wizard) FetchSize(
	ctx context.Context,
	req wizard.RunRequest,
) (downloadjob.Size, error) {
	if m.FetchSizeFn != nil {
		return m.FetchSizeFn(ctx, req)
	}
	return downloadjob.Size{}, nil
}

// doneExecution is an already-finished Execution used by the mock.
type doneExecution struct {
	events  chan wizard.Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
}

func NewDoneExecution(
	outcome domainRuntime.ExecutionOutcome,
) wizard.Execution {
	e := &doneExecution{
		events:  make(chan wizard.Event, 1),
		done:    make(chan struct{}),
		outcome: outcome,
	}
	e.events <- wizard.Event{Kind: wizard.EventKindEnded, Outcome: outcome}
	close(e.events)
	close(e.done)
	return e
}

func (e *doneExecution) Events() <-chan wizard.Event             { return e.events }
func (e *doneExecution) Done() <-chan struct{}                   { return e.done }
func (e *doneExecution) Outcome() domainRuntime.ExecutionOutcome { return e.outcome }

func (e *doneExecution) Left() *domainRuntime.Process {
	return nil
}
