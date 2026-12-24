package runtimeinternal_test

import (
	"cmp"
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	arrowPID = 4821
	stepPID  = 5000
	sidePID  = 6000
)

var startedAt = time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC)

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
	mu     sync.Mutex
	alive  map[int]bool
	stuck  bool
	ended  []int
	closed []domain.Namespace
	runs   map[int]*fakeExecution
	drains shutdown.Group
	prints *prints
	resume func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	) string
	closing bool
}

type prints struct {
	calls chan string
}

func (p *prints) Open(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) *os.File {
	p.calls <- "open " + method + " " + executionID
	return nil
}

func (p *prints) LastLines(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) string {
	return "last lines of " + method + " " + executionID
}

func (p *prints) Close(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) {
	p.calls <- "close " + method + " " + executionID
}

func (m *machine) wizard() *mocks.Wizard {
	return &mocks.Wizard{
		ProcessAliveFn: func(
			pid int,
		) bool {
			return m.alive[pid]
		},
		IsSameFn: func(
			pid int,
			at time.Time,
		) bool {
			return m.alive[pid] && at.Equal(startedAt)
		},
		EndProcessFn: m.end,
		AttachFn: func(
			_ context.Context,
			pid int,
			_ time.Time,
		) wizard.Execution {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.runs[pid] = newFakeExecution(domainRuntime.ExecutionOutcomeUnknown)
			return m.runs[pid]
		},
	}
}

func (m *machine) end(
	_ context.Context,
	pid int,
) error {
	if m.stuck {
		return os.ErrPermission
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ended = append(m.ended, pid)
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
		Execution: &domainRuntime.Execution{ID: "run-1", Method: method, Steps: steps, PID: pid, StartedAt: startedAt},
	}
}

func withProcess(
	rt domainRuntime.ArrowRuntime,
	hasInterface bool,
) domainRuntime.ArrowRuntime {
	rt.Process = &domainRuntime.Process{PID: arrowPID, StartedAt: startedAt, HasInterface: hasInterface}
	return rt
}

func withSide(
	rt domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	rt.SideRun = &domainRuntime.Execution{ID: "side-1", Method: "backup", PID: sidePID, StartedAt: startedAt}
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
	m.drains = shutdown.NewGroup()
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
		ax, w, runtimeinternal.WithHooks(hooks), runtimeinternal.WithResume(m.resume),
	)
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
			state: domain.ArrowStateAbsent,
		},
		"install, its step had an interface": {
			row:   rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, windowSteps()),
			state: domain.ArrowStateAbsent, ended: []int{stepPID}, closed: true,
		},
		"update": {
			row:   rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, stepPID, plainSteps()),
			state: domain.ArrowStateAbsent,
		},
		"uninstall, its step had an interface that can't be ended": {
			row:   rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, stepPID, windowSteps()),
			stuck: true, state: domain.ArrowStateAbsent, closed: true,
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
			assert.Equal(t, tc.attached, m.runs[arrowPID] != nil)
			assert.Equal(t, tc.closed, len(m.closed) > 0)
			assert.Equal(t, tc.attached, got.Process != nil)
		})
	}
}

func TestRecover_ProcessGoneOrAnother_EndsNothing(
	t *testing.T,
) {
	reused := startedAt.Add(-time.Hour)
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
			row.Process.StartedAt = reused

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

type askedOutput struct {
	previous string
	runs     []string
}

func (a *askedOutput) resume(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) string {
	a.runs = append(a.runs, method+" "+executionID)
	return cmp.Or(executionID, a.previous)
}

func TestRecover_TakenBack_KeepsItsOutput(
	t *testing.T,
) {
	tests := map[string]struct {
		state    domain.ArrowState
		method   string
		previous string
		want     string
	}{
		"while it was running":  {domain.ArrowStateRunning, "start", "", "start run-1"},
		"while it was stopping": {domain.ArrowStateStopping, domain.MethodStop, "run-0", "_execute "},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			asked := &askedOutput{previous: tc.previous}
			m := &machine{alive: map[int]bool{arrowPID: true}, prints: &prints{calls: make(chan string, 1)}}
			m.resume = asked.resume

			_, got := recoverRow(t, m, withProcess(rowOf(tc.state, tc.method, arrowPID, plainSteps()), false))
			m.runs[arrowPID].close()

			assert.Equal(t, []string{tc.want}, asked.runs)
			assert.Equal(t, cmp.Or(tc.previous, "run-1"), got.Execution.ID)
			assert.Equal(t, "close "+got.Execution.Method+" "+got.Execution.ID, <-m.prints.calls)
		})
	}
}
