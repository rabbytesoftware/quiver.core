package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
		"install, its step can't be ended": {
			row:   rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, plainSteps()),
			stuck: true, state: domain.ArrowStateAbsent,
		},
		"uninstall": {
			row:   rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, stepPID, plainSteps()),
			state: domain.ArrowStateReady, ended: []int{stepPID},
		},
		"uninstall, its step can't be ended": {
			row:   rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, stepPID, plainSteps()),
			stuck: true, state: domain.ArrowStateReady,
		},
		"draining, no interface": {
			row:   rowOf(domain.ArrowStateDraining, domain.MethodExecute, stepPID, plainSteps()),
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
			var marked, takenAway []domain.Namespace
			catalog := &mockCatalog{listResult: tc.catalogued}

			runtimeinternal.RecoverTransients(t.Context(), catalog.listFn(), onlyTestNs, ax, (&machine{}).wizard(),
				runtimeinternal.WithHooks(runtimeinternal.CatalogHooks{MarkUninstalled: marking(&marked)}),
				runtimeinternal.WithTakenAway(noting(&takenAway, nil)))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.State)
			assert.Equal(t, tc.marked, marked)
			assert.Equal(t, tc.marked, takenAway)
		})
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

func TestRecover_AStepThatCannotBeEnded_FailsWithTheReason(
	t *testing.T,
) {
	tests := map[string]struct {
		row   domainRuntime.ArrowRuntime
		state domain.ArrowState
	}{
		"install":   {rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, twoSteps()), domain.ArrowStateAbsent},
		"update":    {rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, stepPID, twoSteps()), domain.ArrowStateReady},
		"uninstall": {rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, stepPID, twoSteps()), domain.ArrowStateReady},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{stepPID: true}, stuck: true}
			tc.row.Execution.JobID = "job-1"

			_, got := recoverRow(t, m, tc.row)

			assert.Equal(t, domainRuntime.ArrowRuntime{
				Ref:     testNs(),
				State:   tc.state,
				Unended: &domainRuntime.Process{Family: tc.row.Execution.Family},
				LastReturn: &domainRuntime.Return{
					ExecutionID: "run-1",
					Method:      tc.row.Execution.Method,
					Outcome:     domainRuntime.ExecutionOutcomeFailed,
					Steps:       failedAtTheSecond("process 5000 was left behind when Core ended and can't be ended: permission denied"),
					JobID:       "job-1",
				},
			}, got)
		})
	}
}

func TestRecover_AMethodBesideThatCannotBeEnded_FailsWithTheReason(
	t *testing.T,
) {
	row := withSide(domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateReady})
	row.SideRun.Steps = twoSteps()
	m := &machine{alive: map[int]bool{sidePID: true}, stuck: true}

	_, got := recoverRow(t, m, row)

	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref:     testNs(),
		State:   domain.ArrowStateReady,
		Unended: &domainRuntime.Process{Family: row.SideRun.Family},
		LastSideReturn: &domainRuntime.Return{
			ExecutionID: "side-1",
			Method:      "backup",
			Outcome:     domainRuntime.ExecutionOutcomeFailed,
			Steps:       failedAtTheSecond("process 6000 was left behind when Core ended and can't be ended: permission denied"),
		},
	}, got)
}

func TestRecover_OnlyWhatTheFirstProcessStartedLives_IsTheProgramAllTheSame(
	t *testing.T,
) {
	const child = 5001
	tests := map[string]struct {
		row   domainRuntime.ArrowRuntime
		ended []int
		runs  bool
	}{
		"an install": {rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, plainSteps()), []int{stepPID}, false},
		"it runs":    {withProcess(rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()), false), nil, true},
		"it stops":   {withProcess(rowOf(domain.ArrowStateStopping, domain.MethodStop, 0, plainSteps()), false), nil, true},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{}, member: child}

			_, got := recoverRow(t, m, tc.row)

			assert.Equal(t, tc.ended, m.ended)
			assert.Equal(t, tc.runs, got.State == domain.ArrowStateRunning)
			assert.Equal(t, tc.runs, m.runs[arrowPID] != nil)
		})
	}
}
