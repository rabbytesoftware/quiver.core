package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	arrowPID = 4821
	stepPID  = 5000
	sidePID  = 6000
)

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

func TestRecoverTransients_TellsWhatAnInterruptedRunLeft(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1.0.0")
	listed := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}
	testCases := []struct {
		name string
		err  error
		run  domainRuntime.ArrowRuntime
		want []placement.Run
	}{
		{name: "an install", run: cutOff(domain.ArrowStateInstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "an update", run: cutOff(domain.ArrowStateUpdating), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "an uninstall", run: cutOff(domain.ArrowStateUninstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "one that can't be recorded", err: errBoom, run: cutOff(domain.ArrowStateInstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "a stop", run: cutOff(domain.ArrowStateStopping)},
		{name: "a start", run: cutOff(domain.ArrowStateRunning)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.Send(context.Background(), seededRow{row: tc.run})
			require.NoError(t, err)
			apps := &placedApps{err: tc.err}

			hooks := runtimeinternal.WithHooks(runtimeinternal.CatalogHooks{Placement: apps, Drains: shutdown.NewGroup()})

			runtimeinternal.RecoverTransients(context.Background(), listed.listFn(), noStored, ax, &mocks.Wizard{}, hooks)

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, apps.interrupted)
			assert.Nil(t, got.Execution, "the row is recovered whatever is recorded of its app")
		})
	}
}

func cutOff(
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       "github.com/user/repo@v1.0.0",
		State:     state,
		Execution: &domainRuntime.Execution{ID: "cut", Method: "cut off", WorkDir: "/tmp/w"},
	}
}

func noStored(
	context.Context,
) ([]domain.Namespace, error) {
	return nil, nil
}

func savedWithoutABirth(
	state domain.ArrowState,
	method string,
	steps []domainRuntime.StepProgress,
) domainRuntime.ArrowRuntime {
	row := rowOf(state, method, arrowPID, steps)
	row.Execution.Birth = ""
	row.Execution.WorkDir = "/arrow"
	return row
}

func startedSteps() []domainRuntime.StepProgress {
	steps := plainSteps()
	steps[0].Status = domainRuntime.StepStatusRunning
	return steps
}

func pendingSteps() []domainRuntime.StepProgress {
	steps := plainSteps()
	steps[0].Status = domainRuntime.StepStatusPending
	return steps
}

func TestRecover_SavedWithoutABirth_IsTakenBackOnlyWhenItIsRecognised(
	t *testing.T,
) {
	wasDetached := savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, pendingSteps())
	unknown := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: arrowPID}, Own: []string{"/arrow"}}}
	known := started(arrowPID)
	withWindow := known
	withWindow.HasInterface = true
	wasDetached.Process = unknown
	detached := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateDetached, Process: unknown}
	tests := map[string]struct {
		row     domainRuntime.ArrowRuntime
		is      wizard.Recognition
		isGone  bool
		state   domain.ArrowState
		process *domainRuntime.Process
		ended   []int
	}{
		"running, recognised": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()), is: wizard.RecognitionArrow,
			state: domain.ArrowStateRunning, process: &known,
		},
		"running, recognised, with an interface": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, windowSteps()), is: wizard.RecognitionArrow,
			state: domain.ArrowStateReady, ended: []int{arrowPID},
		},
		"running, a stranger": {
			row:   savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()),
			state: domain.ArrowStateDetached, process: unknown,
		},
		"running, gone": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()), isGone: true,
			state: domain.ArrowStateReady,
		},
		"stopping, recognised": {
			row: savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, pendingSteps()), is: wizard.RecognitionArrow,
			state: domain.ArrowStateRunning, process: &known,
		},
		"stopping, the number may be a stop step's own": {
			row: savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, startedSteps()), is: wizard.RecognitionArrow,
			state: domain.ArrowStateDetached, process: unknown,
		},
		"stopping, it was detached before": {
			row:   wasDetached,
			state: domain.ArrowStateDetached, process: unknown,
		},
		"running, the number was given to another one": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()), is: wizard.RecognitionNobody,
			state: domain.ArrowStateReady,
		},
		"stopping, the number was given to another one": {
			row: wasDetached, is: wizard.RecognitionNobody,
			state: domain.ArrowStateReady,
		},
		"detached, a stranger": {
			row:   detached,
			state: domain.ArrowStateDetached, process: unknown,
		},
		"detached, the number was given to another one": {
			row: detached, is: wizard.RecognitionNobody,
			state: domain.ArrowStateReady,
		},
		"stopping, gone": {
			row: savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, pendingSteps()), isGone: true,
			state: domain.ArrowStateReady,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: !tc.isGone}, recognition: tc.is}

			_, got := recoverRow(t, m, tc.row)

			assert.Equal(t, tc.state, got.State)
			assert.Equal(t, tc.process, got.Process)
			assert.Equal(t, tc.ended, m.ended)
			assert.Equal(t, tc.state == domain.ArrowStateRunning, m.runs[arrowPID] != nil)
		})
	}
}
