package runtimeinternal_test

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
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
	mu          sync.Mutex
	alive       map[int]bool
	member      int
	stuck       bool
	ended       []int
	closed      []domain.Namespace
	runs        map[int]*fakeExecution
	drains      lingering
	prints      *prints
	ports       []domain.Namespace
	asked       chan struct{}
	closing     bool
	late        int
	recognition wizard.Recognition
	successor   *domainRuntime.Process
	request     wizard.RecogniseRequest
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

type prints struct {
	calls chan string
}

func (p *prints) Open(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) transcript.Sheet {
	p.calls <- "open " + method + " " + executionID
	return transcript.Sheet{}
}

func (p *prints) LastLines(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
	_ transcript.Part,
) string {
	return "last lines of " + method + " " + executionID
}

func (p *prints) NoteWriters(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
	writers []domainRuntime.ProcessID,
) {
	p.calls <- fmt.Sprint("writers ", method, " ", executionID, " ", writers)
}

func (p *prints) Close(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) {
	p.calls <- "close " + method + " " + executionID
}

func (p *prints) Remove(
	context.Context,
	domain.Namespace,
) {
	p.calls <- "remove"
}

func (p *prints) Resume(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) {
	p.calls <- "resume " + method + " " + executionID
}

func (m *machine) next() domainRuntime.Process {
	if m.successor == nil {
		return domainRuntime.Process{}
	}
	return *m.successor
}

func (m *machine) wizard() *mocks.Wizard {
	return &mocks.Wizard{
		IsSameFn: func(
			process domainRuntime.ProcessID,
		) bool {
			return m.alive[process.PID] && process == program(process.PID)
		},
		IsTakenFn: func(
			pid int,
		) bool {
			return m.alive[pid]
		},
		RecogniseFn: func(
			_ context.Context,
			request wizard.RecogniseRequest,
		) (domainRuntime.Process, wizard.Recognition) {
			m.request = request
			if request.Before.IsZero() {
				return domainRuntime.Process{}, wizard.RecognitionStranger
			}
			return started(request.PID), cmp.Or(m.recognition, wizard.RecognitionStranger)
		},
		SuccessorFn: func(
			context.Context,
			domainRuntime.Process,
		) (domainRuntime.Process, bool) {
			return m.next(), m.successor != nil
		},
		LivingFn:     m.living,
		EndProcessFn: m.end,
		AttachFn: func(
			_ context.Context,
			process domainRuntime.Process,
		) wizard.Execution {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.runs[process.PID] = newFakeExecution(domainRuntime.ExecutionOutcomeUnknown)
			return m.runs[process.PID]
		},
	}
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

func (m *machine) endedLate(
	context.Context,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.late++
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

func withProcess(
	rt domainRuntime.ArrowRuntime,
	hasInterface bool,
) domainRuntime.ArrowRuntime {
	rt.Process = &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(arrowPID)}, HasInterface: hasInterface}
	return rt
}

func withSide(
	rt domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	rt.SideRun = &domainRuntime.Execution{ID: "side-1", Method: "backup", Family: domainRuntime.Family{ProcessID: program(sidePID)}}
	return rt
}

func recoverRow(
	t *testing.T,
	m *machine,
	rt domainRuntime.ArrowRuntime,
) (asynx.Asynx[domainRuntime.ArrowRuntime], domainRuntime.ArrowRuntime) {
	t.Helper()
	ax := newTestAsynxRuntime(t)
	m.runs = map[int]*fakeExecution{}
	m.drains = lingering{Group: shutdown.NewGroup(), left: &sync.WaitGroup{}}
	if m.closing {
		require.NoError(t, m.drains.Stop(t.Context()))
	}
	w := m.wizard()
	hooks := runtimeinternal.CatalogHooks{
		CloseSurface: func(
			ns domain.Namespace,
		) {
			m.closed = append(m.closed, ns)
		},
		Drains: m.drains,
		FollowPorts: func(
			_ context.Context,
			ns domain.Namespace,
		) {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.ports = append(m.ports, ns)
		},
	}
	if m.prints != nil {
		hooks.Printout = m.prints
	}
	require.NoError(t, runtimeinternal.RegisterReactions(ax, hooks, w))
	_, err := ax.SendWait(t.Context(), seededRow{row: rt})
	require.NoError(t, err)

	recoverTransients(t.Context(),
		func(
			context.Context,
		) ([]models.ArrowView, error) {
			return nil, nil
		},
		func(
			context.Context,
		) ([]domain.Namespace, error) {
			return []domain.Namespace{testNs()}, nil
		},
		ax, w, withHooks(hooks), withLateEnds(m.endedLate),
	)
	if m.asked == nil {
		m.drains.left.Wait()
	}
	ax.WaitPublish()
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	return ax, got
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

func noting(
	noted *[]domain.Namespace,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		*noted = append(*noted, ns)
		return err
	}
}

func marking(
	marked *[]domain.Namespace,
) func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		*marked = append(*marked, ns)
		return assert.AnError
	}
}

type recoverySetup struct {
	hooks     runtimeinternal.CatalogHooks
	endedLate func(ctx context.Context)
	takenAway func(ctx context.Context, ns domain.Namespace) error
}

func withHooks(
	hooks runtimeinternal.CatalogHooks,
) func(*recoverySetup) {
	return func(s *recoverySetup) { s.hooks = hooks }
}

func withLateEnds(
	endedLate func(ctx context.Context),
) func(*recoverySetup) {
	return func(s *recoverySetup) { s.endedLate = endedLate }
}

func withTakenAway(
	takenAway func(ctx context.Context, ns domain.Namespace) error,
) func(*recoverySetup) {
	return func(s *recoverySetup) { s.takenAway = takenAway }
}

func recoverTransients(
	ctx context.Context,
	listArrows func(ctx context.Context) ([]models.ArrowView, error),
	listRuntimeAggregates func(ctx context.Context) ([]domain.Namespace, error),
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizard.Wizard,
	changes ...func(*recoverySetup),
) runtimeinternal.Recovery {
	setup := &recoverySetup{
		endedLate: func(context.Context) {},
		takenAway: func(context.Context, domain.Namespace) error { return nil },
	}
	for _, change := range changes {
		change(setup)
	}
	recovery := runtimeinternal.NewRecovery(axRuntime, w, setup.hooks)
	recovery.RecoverTransients(ctx, listArrows, listRuntimeAggregates, setup.endedLate, setup.takenAway)
	return recovery
}
