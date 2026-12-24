package runtimeinternal_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	arrowPID = 4821
	stepPID  = 5000
	sidePID  = 6000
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
	stuck   bool
	ended   []int
	closed  []domain.Namespace
	runs    map[int]*fakeExecution
	drains  lingering
	prints  *prints
	ports   []domain.Namespace
	asked   chan struct{}
	closing bool
	late    int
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
	isStarted := l.Group.Linger(ctx, func(ctx context.Context) {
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

func (m *machine) wizard() *mocks.Wizard {
	return &mocks.Wizard{
		IsSameFn: func(
			process domainRuntime.ProcessID,
		) bool {
			return m.alive[process.PID] && process == program(process.PID)
		},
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

	runtimeinternal.RecoverTransients(t.Context(),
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
		ax, w, runtimeinternal.WithHooks(hooks), runtimeinternal.WithLateEnds(m.endedLate),
	)
	if m.asked == nil {
		m.drains.left.Wait()
	}
	ax.WaitPublish()
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	return ax, got
}

func TestRecover_EveryRowOfTheTable(
	t *testing.T,
) {
	stopWithProgram := rowOf(domain.ArrowStateStopping, domain.MethodStop, stepPID, plainSteps())
	tests := map[string]struct {
		row      domainRuntime.ArrowRuntime
		stuck    bool
		state    domain.ArrowState
		ended    []int
		attached bool
		closed   bool
	}{
		"running, no interface": {
			row:   withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false),
			state: domain.ArrowStateRunning, attached: true,
		},
		"running, with an interface": {
			row:   withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, windowSteps()), true),
			state: domain.ArrowStateReady, ended: []int{arrowPID}, closed: true,
		},
		"running, with an interface that can't be ended": {
			row:   withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, windowSteps()), true),
			stuck: true, state: domain.ArrowStateRunning, attached: true,
		},
		"stopping, no interface": {
			row:   withProcess(rowOf(domain.ArrowStateStopping, domain.MethodStop, 0, plainSteps()), false),
			state: domain.ArrowStateRunning, attached: true,
		},
		"stopping, no interface, a stop step's own program": {
			row:   withProcess(stopWithProgram, false),
			state: domain.ArrowStateRunning, attached: true,
		},
		"stopping, with an interface": {
			row:   withProcess(stopWithProgram, true),
			state: domain.ArrowStateReady, ended: []int{arrowPID}, closed: true,
		},
		"stopping, with an interface that can't be ended": {
			row:   withProcess(stopWithProgram, true),
			stuck: true, state: domain.ArrowStateRunning, attached: true,
		},
		"stopping, saved by an older version": {
			row:   stopWithProgram,
			state: domain.ArrowStateReady,
		},
		"install": {
			row:   rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, plainSteps()),
			state: domain.ArrowStateAbsent, ended: []int{stepPID},
		},
		"install, its step had an interface": {
			row:   rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, windowSteps()),
			state: domain.ArrowStateAbsent, ended: []int{stepPID}, closed: true,
		},
		"update": {
			row:   rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, stepPID, plainSteps()),
			state: domain.ArrowStateReady, ended: []int{stepPID},
		},
		"update, its step can't be ended": {
			row:   rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, stepPID, plainSteps()),
			stuck: true, state: domain.ArrowStateReady,
		},
		"uninstall": {
			row:   rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, stepPID, plainSteps()),
			state: domain.ArrowStateReady,
		},
		"uninstall, its step had an interface that can't be ended": {
			row:   rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, stepPID, windowSteps()),
			stuck: true, state: domain.ArrowStateReady, closed: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: true, stepPID: true}, stuck: tc.stuck}

			_, got := recoverRow(t, m, tc.row)

			assert.Equal(t, tc.state, got.State)
			assert.Equal(t, tc.ended, m.ended)
			assert.Equal(t, tc.stuck || len(tc.ended) > 0, m.late == 1)
			assert.Equal(t, tc.attached, m.runs[arrowPID] != nil)
			assert.Equal(t, tc.closed, len(m.closed) > 0)
			assert.Equal(t, tc.attached, got.Process != nil)
		})
	}
}

func TestRecover_ProcessGoneOrAnother_EndsNothing(
	t *testing.T,
) {
	tests := map[string]struct {
		state domain.ArrowState
		alive bool
	}{
		"running, gone":     {domain.ArrowStateRunning, false},
		"running, another":  {domain.ArrowStateRunning, true},
		"stopping, gone":    {domain.ArrowStateStopping, false},
		"stopping, another": {domain.ArrowStateStopping, true},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: tc.alive}}
			row := withProcess(rowOf(tc.state, domain.MethodExecute, arrowPID, windowSteps()), true)
			row.Process.Birth = "an earlier one"

			_, got := recoverRow(t, m, row)

			assert.Equal(t, domain.ArrowStateReady, got.State)
			assert.Nil(t, got.Process)
			assert.Empty(t, m.ended)
			assert.Empty(t, m.runs)
		})
	}
}

func TestRecover_MethodBeside_IsCancelledAndItsProcessEnded(
	t *testing.T,
) {
	running := withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false)
	stopped := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateReady}
	tests := map[string]struct {
		row   domainRuntime.ArrowRuntime
		alive bool
		ended []int
	}{
		"beside a running arrow": {running, true, []int{sidePID}},
		"its arrow had stopped":  {stopped, true, []int{sidePID}},
		"its process is gone":    {stopped, false, nil},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: true, sidePID: tc.alive}}

			_, got := recoverRow(t, m, withSide(tc.row))

			assert.Equal(t, tc.row.State, got.State)
			assert.Nil(t, got.SideRun)
			assert.Equal(t, tc.ended, m.ended)
			require.NotNil(t, got.LastSideReturn)
			assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, got.LastSideReturn.Outcome)
			assert.Equal(t, "side-1", got.LastSideReturn.ExecutionID)
		})
	}
}

func TestRecover_TakenBack_EndsAsUnknownWithTheSameRun(
	t *testing.T,
) {
	m := &machine{alive: map[int]bool{arrowPID: true}}
	ax, got := recoverRow(t, m, withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false))
	require.Equal(t, "run-1", got.Execution.ID)
	ended, stop, err := ax.Listen("runtime.ended."+testNs().String(), 1)
	require.NoError(t, err)
	defer stop()

	m.runs[arrowPID].close()

	last := (<-ended).Aggregate
	assert.Equal(t, domain.ArrowStateReady, last.State)
	assert.Nil(t, last.Process)
	assert.Equal(t, "run-1", last.LastReturn.ExecutionID)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, last.LastReturn.Outcome)
}

func TestRecover_StoreIsClosed_LeavesTheRow(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	seedInstallingRuntime(t, ax, testNs())
	require.NoError(t, ax.Shutdown(context.Background()))

	assert.NotPanics(t, func() {
		runtimeinternal.RecoverTransients(t.Context(),
			func(
				context.Context,
			) ([]models.ArrowView, error) {
				return nil, assert.AnError
			},
			func(
				context.Context,
			) ([]domain.Namespace, error) {
				return []domain.Namespace{testNs()}, nil
			},
			ax, &mocks.Wizard{},
		)
	})
}

func TestRecover_CoreStopsWhileFollowing_LeavesTheRowRunning(
	t *testing.T,
) {
	m := &machine{alive: map[int]bool{arrowPID: true}}
	ax, before := recoverRow(t, m, withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false))

	m.runs[arrowPID].outcome = ""
	m.runs[arrowPID].close()

	require.NoError(t, m.drains.Stop(t.Context()))
	after, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestRecover_CoreIsAlreadyStopping_LeavesTheRow(
	t *testing.T,
) {
	m := &machine{alive: map[int]bool{arrowPID: true}, closing: true}
	row := withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false)

	_, got := recoverRow(t, m, row)

	m.runs[arrowPID].close()

	assert.Equal(t, row, got)
}

func stoppingOf(
	stopped *domainRuntime.Execution,
) domainRuntime.ArrowRuntime {
	row := rowOf(domain.ArrowStateStopping, domain.MethodStop, 0, plainSteps())
	row.Execution.Stops = stopped
	return row
}

func TestRecover_TakenBack_KeepsItsRunAndOutput(
	t *testing.T,
) {
	tests := map[string]struct {
		row domainRuntime.ArrowRuntime
		run string
	}{
		"while it was running":       {rowOf(domain.ArrowStateRunning, "start", arrowPID, plainSteps()), "start run-1"},
		"while it was stopping":      {stoppingOf(&domainRuntime.Execution{ID: "run-0", Method: "start"}), "start run-0"},
		"stopping, nobody's program": {stoppingOf(nil), "_execute run-1"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: true}, prints: &prints{calls: make(chan string, 2)}}

			_, got := recoverRow(t, m, withProcess(tc.row, false))
			m.runs[arrowPID].close()

			assert.Equal(t, tc.run, got.Execution.Method+" "+got.Execution.ID)
			assert.Equal(t, program(arrowPID), got.Execution.ProcessID)
			assert.Equal(t, "resume "+tc.run, <-m.prints.calls)
			assert.Equal(t, "close "+tc.run, <-m.prints.calls)
		})
	}
}

func TestRecover_TakenBack_IsStillAServiceWithItsPorts(
	t *testing.T,
) {
	running := rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps())
	running.Execution.Ports, running.Execution.Service = []string{"GAME_PORT"}, true
	stopping := stoppingOf(running.Execution)
	for name, row := range map[string]domainRuntime.ArrowRuntime{"running": running, "stopping": stopping} {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: true}}

			_, got := recoverRow(t, m, withProcess(row, false))

			assert.Equal(t, domain.ArrowStateRunning, got.State)
			assert.True(t, got.Execution.Service)
			assert.Equal(t, []string{"GAME_PORT"}, got.Execution.Ports)
			assert.Equal(t, []domain.Namespace{testNs()}, m.ports)
		})
	}
}

func TestRecover_LeftBehindProgramTakesLong_TheStartDoesNotWait(
	t *testing.T,
) {
	row := withSide(withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, windowSteps()), true))
	m := &machine{alive: map[int]bool{arrowPID: true, sidePID: true}, asked: make(chan struct{})}

	ax, during := recoverRow(t, m, row)
	assert.Equal(t, row, during)

	close(m.asked)
	m.drains.left.Wait()
	after, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, after.State)
	assert.Nil(t, after.Process)
	assert.Nil(t, after.SideRun)
	assert.ElementsMatch(t, []int{arrowPID, sidePID}, m.ended)
}

func TestRecover_AnotherRunBeganMeanwhile_IsLeftAlone(
	t *testing.T,
) {
	m := &machine{alive: map[int]bool{arrowPID: true}, asked: make(chan struct{})}
	ax, _ := recoverRow(t, m, withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, windowSteps()), true))
	newer := withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, stepPID, windowSteps()), true)
	newer.Execution.ID = "run-2"
	_, err := ax.SendWait(t.Context(), seededRow{row: newer})
	require.NoError(t, err)

	close(m.asked)
	m.drains.left.Wait()

	after, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, newer, after)
	assert.Empty(t, m.closed)
}

func TestRecover_ACutOffUninstall_GoesByWhoWantedTheArrow(
	t *testing.T,
) {
	tests := map[string]struct {
		catalogued []models.ArrowView
		want       domain.ArrowState
		marked     []domain.Namespace
	}{
		"a dependency being taken away": {catalogueOf(domain.Arrow{}), domain.ArrowStateAbsent, []domain.Namespace{testNs()}},
		"the person installed it":       {catalogueOf(domain.Arrow{UserInstalled: true}), domain.ArrowStateReady, nil},
		"nobody knows":                  {nil, domain.ArrowStateReady, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			row := rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, 0, plainSteps())
			_, err := ax.SendWait(t.Context(), seededRow{row: row})
			require.NoError(t, err)
			var marked []domain.Namespace
			catalog := &mockCatalog{listResult: tc.catalogued}

			runtimeinternal.RecoverTransients(t.Context(), catalog.listFn(), onlyTestNs, ax, (&machine{}).wizard(),
				runtimeinternal.WithHooks(runtimeinternal.CatalogHooks{MarkUninstalled: marking(&marked)}))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.State)
			assert.Equal(t, tc.marked, marked)
		})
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

func onlyTestNs(
	context.Context,
) ([]domain.Namespace, error) {
	return []domain.Namespace{testNs()}, nil
}

func catalogueOf(
	arrow domain.Arrow,
) []models.ArrowView {
	return []models.ArrowView{{Versions: []models.VersionView{{Namespace: testNs(), Metadata: arrow}}}}
}

func TestRecover_AStepThatStillLives_KeepsItsRowUntilItHasEnded(
	t *testing.T,
) {
	row := rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, stepPID, plainSteps())
	m := &machine{alive: map[int]bool{stepPID: true}, asked: make(chan struct{})}

	ax, during := recoverRow(t, m, row)
	assert.Equal(t, row, during)

	close(m.asked)
	m.drains.left.Wait()
	after, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, after.State)
}
