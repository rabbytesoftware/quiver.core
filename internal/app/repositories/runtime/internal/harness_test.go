package runtimeinternal_test

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func program(
	pid int,
) domainRuntime.ProcessID {
	if pid == 0 {
		return domainRuntime.ProcessID{}
	}
	return domainRuntime.ProcessID{PID: pid, Birth: "1"}
}

func started(
	pid int,
) domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(pid), Group: pid}}
}

type seededRow struct {
	row domainRuntime.ArrowRuntime
}

func (c seededRow) AggregateID() string {
	return c.row.Ref.String()
}

func (c seededRow) EventName() string {
	return "runtime.seeded." + c.row.Ref.String()
}

func (c seededRow) ShouldSnapshot() bool {
	return true
}

func (c seededRow) Validate(
	_ *domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c seededRow) EmitEvent(
	_ *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return c.row
}

type machine struct {
	mu      sync.Mutex
	alive   map[int]bool
	member  int
	stuck   bool
	ended   []int
	closed  []domain.Namespace
	runs    map[int]*fakeExecution
	drains  lingering
	asked   chan struct{}
	closing bool
}

type lingering struct {
	shutdown.Group
	left *sync.WaitGroup
}

func (l lingering) Linger(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) bool {
	l.left.Add(1)
	isStarted := l.Group.Linger(ctx, func(
		ctx context.Context,
	) {
		defer l.left.Done()
		run(ctx)
	})
	if !isStarted {
		l.left.Done()
	}
	return isStarted
}

func (m *machine) living(
	process domainRuntime.Process,
) *domainRuntime.Process {
	if !process.IsIdentified() {
		return nil
	}
	if m.member > 0 {
		process.PID = m.member
		return &process
	}
	if m.alive[process.PID] && process.ProcessID == program(process.PID) {
		return &process
	}
	return nil
}

func (m *machine) end(
	_ context.Context,
	process domainRuntime.Process,
) error {
	if m.asked != nil {
		<-m.asked
	}
	if m.stuck {
		return os.ErrPermission
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ended = append(m.ended, process.PID)
	return nil
}

func plainSteps() []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Step: domainStep.NewRunStep("Go", "go", false, "", true)}}
}

func windowSteps() []domainRuntime.StepProgress {
	step := domainStep.NewRunStep("Show", "show", false, "", true).WithUI(domainStep.UIOptions{})
	return []domainRuntime.StepProgress{{Step: step}}
}

func rowOf(
	state domain.ArrowState,
	method string,
	pid int,
	steps []domainRuntime.StepProgress,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       testNs(),
		State:     state,
		Execution: &domainRuntime.Execution{ID: "run-1", Method: method, Steps: steps, Family: domainRuntime.Family{ProcessID: program(pid)}},
	}
}

type fakeExecution struct {
	events  chan wizard.Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
	left    *domainRuntime.Process
}

func newFakeExecution(
	outcome domainRuntime.ExecutionOutcome,
) *fakeExecution {
	return &fakeExecution{
		events:  make(chan wizard.Event, 16),
		done:    make(chan struct{}),
		outcome: outcome,
	}
}

func (e *fakeExecution) Events() <-chan wizard.Event { return e.events }

func (e *fakeExecution) Done() <-chan struct{} { return e.done }

func (e *fakeExecution) Outcome() domainRuntime.ExecutionOutcome { return e.outcome }

func (e *fakeExecution) Left() *domainRuntime.Process { return e.left }

func (e *fakeExecution) emit(
	evt wizard.Event,
) {
	e.events <- evt
}

func (e *fakeExecution) close() {
	close(e.events)
	close(e.done)
}

const testExecutionID = "exec-1"

func newTestAsynxRuntimeForHooks(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func testStep() domainStep.Step {
	return domainStep.NewRunStep("test step", "echo hi", false, "", true)
}

func seedRunningRuntimeForHooks(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.BeginExecution{
		Namespace:   ns,
		ExecutionID: testExecutionID,
		Method:      domain.MethodExecute,
		Steps:       domainStep.StepList{testStep()},
	})
	require.NoError(t, err)
}

func seedInstallingRuntimeForHooks(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{
		Namespace:   ns,
		ExecutionID: testExecutionID,
		Steps:       domainStep.StepList{testStep()},
	})
	require.NoError(t, err)
}

func seedUninstallingRuntimeForHooks(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.BeginUninstall{
		Namespace:   ns,
		ExecutionID: testExecutionID,
		Steps:       domainStep.StepList{testStep()},
	})
	require.NoError(t, err)
}

func noopMarkInstalled(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	return nil
}

func noopMarkUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return nil
}

func noopMarkLastUsed(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	return nil
}

func stoppingOf(
	stopped *domainRuntime.Execution,
) domainRuntime.ArrowRuntime {
	row := rowOf(domain.ArrowStateStopping, domain.MethodStop, 0, plainSteps())
	row.Execution.Stops = stopped
	return row
}

func twoSteps() []domainRuntime.StepProgress {
	steps := slices.Concat(plainSteps(), plainSteps())
	steps[0].Status = domainRuntime.StepStatusCompleted
	steps[1].Index, steps[1].Status = 1, domainRuntime.StepStatusRunning
	return steps
}

func failedAtTheSecond(
	message string,
) []domainRuntime.StepProgress {
	steps := twoSteps()
	steps[1].Status, steps[1].Error = domainRuntime.StepStatusFailed, &message
	return steps
}

type recoverySetup struct {
	hooks runtimeinternal.CatalogHooks
}

func withHooks(
	hooks runtimeinternal.CatalogHooks,
) func(*recoverySetup) {
	return func(s *recoverySetup) { s.hooks = hooks }
}
