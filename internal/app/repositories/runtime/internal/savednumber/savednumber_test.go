package savednumber_test

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/savednumber"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const (
	arrow   = domain.Namespace("github.com/user/repo@v1.0.0")
	saved   = 4821
	another = 5000
	never   = -1
)

type savedRow struct {
	row domainRuntime.ArrowRuntime
}

func (savedRow) AggregateID() string {
	return arrow.String()
}

func (savedRow) EventName() string {
	return "runtime.saved." + arrow.String()
}

func (savedRow) ShouldSnapshot() bool {
	return true
}

func (savedRow) Validate(
	*domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (s savedRow) EmitEvent(
	*domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return s.row
}

func rowWith(
	method string,
	pid int,
	status domainRuntime.StepStatus,
) domainRuntime.ArrowRuntime {
	step := domainStep.NewRunStep("Go", "go", false, "", true)
	run := &domainRuntime.Execution{ID: "run-1", Method: method, Steps: []domainRuntime.StepProgress{{Step: step, Status: status}}}
	run.PID = pid
	return domainRuntime.ArrowRuntime{Ref: arrow, State: domain.ArrowStateRunning, Execution: run}
}

func besides(
	row domainRuntime.ArrowRuntime,
	pid int,
) domainRuntime.ArrowRuntime {
	row.Process = &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: pid}}}
	return row
}

func newRuntimes(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func saveAll(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	rows []domainRuntime.ArrowRuntime,
) map[int]time.Time {
	t.Helper()
	times := map[int]time.Time{never: {}}
	for i, row := range rows {
		event, err := ax.SendWait(t.Context(), savedRow{row: row})
		require.NoError(t, err)
		times[i] = event.OccurredAt
	}
	return times
}

func TestSavedAt_IsTheTimeOfTheEventThatSavedTheNumber(
	t *testing.T,
) {
	running := rowWith(domain.MethodExecute, saved, domainRuntime.StepStatusRunning)
	detached := besides(domainRuntime.ArrowRuntime{Ref: arrow, State: domain.ArrowStateDetached}, saved)
	tests := map[string]struct {
		rows []domainRuntime.ArrowRuntime
		want int
	}{
		"saved while it ran": {[]domainRuntime.ArrowRuntime{running, detached}, 0},
		"saved again after another one": {
			[]domainRuntime.ArrowRuntime{running, rowWith(domain.MethodExecute, another, domainRuntime.StepStatusRunning), running}, 2,
		},
		"known before the stop": {
			[]domainRuntime.ArrowRuntime{running, besides(rowWith(domain.MethodStop, another, domainRuntime.StepStatusRunning), saved)}, 0,
		},
		"saved beside a stop step": {
			[]domainRuntime.ArrowRuntime{besides(rowWith(domain.MethodStop, another, domainRuntime.StepStatusRunning), saved)}, 0,
		},
		"saved by a stop with no step begun": {
			[]domainRuntime.ArrowRuntime{rowWith(domain.MethodStop, saved, domainRuntime.StepStatusPending)}, 0,
		},
		"saved by a stop step": {
			[]domainRuntime.ArrowRuntime{
				rowWith(domain.MethodExecute, another, domainRuntime.StepStatusRunning),
				rowWith(domain.MethodStop, saved, domainRuntime.StepStatusRunning),
				detached,
			}, never,
		},
		"saved never": {[]domainRuntime.ArrowRuntime{rowWith(domain.MethodExecute, another, domainRuntime.StepStatusRunning)}, never},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newRuntimes(t)
			times := saveAll(t, ax, tc.rows)

			at, err := savednumber.SavedAt(t.Context(), ax, arrow, saved)

			require.NoError(t, err)
			assert.True(t, times[tc.want].Equal(at))
		})
	}
}

func TestSavedAt_EventsCannotBeRead_IsAnError(
	t *testing.T,
) {
	ax := newRuntimes(t)
	_, err := ax.SendWait(t.Context(), savedRow{row: rowWith(domain.MethodExecute, saved, domainRuntime.StepStatusRunning)})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	at, err := savednumber.SavedAt(ctx, ax, arrow, saved)

	require.ErrorIs(t, err, context.Canceled)
	assert.True(t, at.IsZero())
}
