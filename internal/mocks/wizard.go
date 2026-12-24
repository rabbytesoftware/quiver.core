package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Wizard struct {
	StartFn        func(ctx context.Context, req wizard.RunRequest) wizard.Execution
	ProbeFn        func(ctx context.Context, req wizard.RunRequest) error
	ShutdownFn     func(ctx context.Context) error
	ProcessAliveFn func(pid int) bool
	PathStatusFn   func(ctx context.Context) (wizard.PathStatus, error)
	SetupPathFn    func(ctx context.Context) (wizard.PathStatus, error)
	FetchFn        func(ctx context.Context, req wizard.RunRequest, report func(progress downloadjob.Progress)) error
	FetchSizeFn    func(ctx context.Context, req wizard.RunRequest) (downloadjob.Size, error)
	BlockStart     chan struct{}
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

func (m *Wizard) ProcessAlive(pid int) bool {
	if m.ProcessAliveFn != nil {
		return m.ProcessAliveFn(pid)
	}
	return false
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
