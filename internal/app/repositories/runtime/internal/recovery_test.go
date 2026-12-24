package runtimeinternal_test

import (
	"context"
	"sync"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRecoverTransients_TellsWhatARunLeftOfTheApp(
	t *testing.T,
) {
	left := func(
		method string,
		outcome domainRuntime.ExecutionOutcome,
	) []placement.Run {
		return []placement.Run{{Namespace: testNs(), Method: method, WorkDir: "/arrow", Outcome: outcome}}
	}
	completed := twoSteps()
	completed[1].Status = domainRuntime.StepStatusCompleted
	running := map[int]bool{stepPID: true}
	tests := map[string]struct {
		row     domainRuntime.ArrowRuntime
		alive   map[int]bool
		isStuck bool
		err     error
		want    []placement.Run
	}{
		"an install that was cut off": {
			row:  rowOf(domain.ArrowStateInstalling, domain.MethodInstall, 0, twoSteps()),
			want: left(domain.MethodInstall, domainRuntime.ExecutionOutcomeCancelled),
		},
		"an update that was cut off": {
			row:  rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, 0, twoSteps()),
			want: left(domain.MethodUpdate, domainRuntime.ExecutionOutcomeCancelled),
		},
		"an uninstall that was cut off": {
			row:  rowOf(domain.ArrowStateUninstalling, domain.MethodUninstall, 0, twoSteps()),
			want: left(domain.MethodUninstall, domainRuntime.ExecutionOutcomeCancelled),
		},
		"an install whose step had to be ended": {
			row:   rowOf(domain.ArrowStateInstalling, domain.MethodInstall, stepPID, twoSteps()),
			alive: running,
			want:  left(domain.MethodInstall, domainRuntime.ExecutionOutcomeCancelled),
		},
		"an update whose step can't be ended": {
			row:   rowOf(domain.ArrowStateUpdating, domain.MethodUpdate, stepPID, twoSteps()),
			alive: running, isStuck: true,
			want: left(domain.MethodUpdate, domainRuntime.ExecutionOutcomeFailed),
		},
		"an install whose steps had all ended": {
			row:  rowOf(domain.ArrowStateInstalling, domain.MethodInstall, 0, completed),
			want: left(domain.MethodInstall, domainRuntime.ExecutionOutcomeSuccess),
		},
		"one that can't be recorded": {
			row:  rowOf(domain.ArrowStateInstalling, domain.MethodInstall, 0, twoSteps()),
			err:  errBoom,
			want: left(domain.MethodInstall, domainRuntime.ExecutionOutcomeCancelled),
		},
		"a stop":  {row: rowOf(domain.ArrowStateStopping, domain.MethodStop, 0, twoSteps())},
		"a start": {row: rowOf(domain.ArrowStateRunning, domain.MethodExecute, 0, twoSteps())},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			tc.row.Execution.WorkDir = "/arrow"
			ax := newTestAsynxRuntime(t)
			_, err := ax.SendWait(t.Context(), seededRow{row: tc.row})
			require.NoError(t, err)
			drains := lingering{Group: shutdown.NewGroup(), left: &sync.WaitGroup{}}
			apps := &placedApps{err: tc.err}
			m := &machine{alive: tc.alive, stuck: tc.isStuck}
			hooks := (&stamps{}).hooks()
			hooks.Placement, hooks.Drains = apps, drains

			recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, m.wizard(), withHooks(hooks))
			drains.left.Wait()

			got, err := ax.Get(context.Background(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, apps.ended)
			assert.Nil(t, got.Execution, "the row is recovered whatever is recorded of its app")
		})
	}
}

func TestRecoverTransients_RecordsTheAppBeforeTheRowIsAtRest(
	t *testing.T,
) {
	completed := twoSteps()
	completed[1].Status = domainRuntime.StepStatusCompleted
	tests := map[string][]domainRuntime.StepProgress{"cut off": twoSteps(), "concluded": completed}
	for name, steps := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.SendWait(t.Context(), seededRow{row: rowOf(domain.ArrowStateInstalling, domain.MethodInstall, 0, steps)})
			require.NoError(t, err)
			var states []domain.ArrowState
			hooks := (&stamps{}).hooks()
			hooks.Drains = shutdown.NewGroup()
			hooks.Placement = notingTheState(t, ax, &states)

			recoverTransients(t.Context(), (&mockCatalog{}).listFn(), onlyTestNs, ax, (&machine{}).wizard(), withHooks(hooks))

			assert.Equal(t, []domain.ArrowState{domain.ArrowStateInstalling}, states)
		})
	}
}

func notingTheState(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	states *[]domain.ArrowState,
) toldApps {
	return func() {
		row, err := ax.Get(t.Context(), testNs().String())
		require.NoError(t, err)
		*states = append(*states, row.State)
	}
}
