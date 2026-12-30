package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Wizard struct {
	Line fns.Line

	StartFn      func(ctx context.Context, req wizard.RunRequest) wizard.Execution
	ResumeFn     func(ctx context.Context, req wizard.RunRequest) wizard.Execution
	EndProgramFn func(
		ctx context.Context,
		ns domain.Namespace,
		pid int,
		startedAt string,
	) error
	ProbeFn      func(ctx context.Context, req wizard.RunRequest) error
	ShutdownFn   func(ctx context.Context) error
	PathStatusFn func(ctx context.Context) (wizard.PathStatus, error)
	SetupPathFn  func(ctx context.Context) (wizard.PathStatus, error)
	ReadOutputFn func(ctx context.Context, query wizard.OutputQuery) (domainRuntime.Output, error)
	MoveOutputFn func(ctx context.Context, from, to domain.Namespace)
	DropOutputFn func(ctx context.Context, ns domain.Namespace)
	BlockStart   chan struct{}
	PlacedIn     []string

	Library       wizard.Library
	LookForAppsFn func(ctx context.Context)
}

func (m *Wizard) Downloads() fns.LineControl {
	if m.Line == nil {
		return fns.NewLine()
	}
	return m.Line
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

func (m *Wizard) Resume(
	ctx context.Context,
	req wizard.RunRequest,
) wizard.Execution {
	if m.ResumeFn != nil {
		return m.ResumeFn(ctx, req)
	}
	return NewDoneExecution(domainRuntime.ExecutionOutcomeUnknown)
}

func (m *Wizard) EndProgram(
	ctx context.Context,
	ns domain.Namespace,
	pid int,
	startedAt string,
) error {
	if m.EndProgramFn != nil {
		return m.EndProgramFn(ctx, ns, pid, startedAt)
	}
	return nil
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

func (m *Wizard) WatchApps(
	_ context.Context,
	library wizard.Library,
) {
	m.Library = library
}

func (m *Wizard) LookForApps(
	ctx context.Context,
) {
	if m.LookForAppsFn != nil {
		m.LookForAppsFn(ctx)
	}
}

func (m *Wizard) ReadOutput(
	ctx context.Context,
	query wizard.OutputQuery,
) (domainRuntime.Output, error) {
	if m.ReadOutputFn != nil {
		return m.ReadOutputFn(ctx, query)
	}
	return domainRuntime.Output{}, nil
}

func (m *Wizard) MoveOutput(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) {
	if m.MoveOutputFn != nil {
		m.MoveOutputFn(ctx, from, to)
	}
}

func (m *Wizard) DropOutput(
	ctx context.Context,
	ns domain.Namespace,
) {
	if m.DropOutputFn != nil {
		m.DropOutputFn(ctx, ns)
	}
}

func (m *Wizard) MovedApps(
	context.Context,
	string,
) ([]string, error) {
	return nil, nil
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

func (m *Wizard) PlaceEntries(
	_ context.Context,
	_ *domain.Arrow,
	workDir string,
) {
	m.PlacedIn = append(m.PlacedIn, workDir)
}
