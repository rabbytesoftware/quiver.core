package retarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type switched struct {
	rows     map[domain.Namespace]*domain.Arrow
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
	folders  map[domain.Namespace]string
	ports    map[domain.Namespace]string
	outputs  map[domain.Namespace]string
	installs []domain.Namespace
}

func (w *world) result() switched {
	return switched{rows: w.rows, runtimes: w.runtimes, folders: w.folders, ports: w.ports, outputs: w.outputs, installs: w.installs}
}

func afterTheSwitch() switched {
	return switched{
		rows: map[domain.Namespace]*domain.Arrow{nightly: {
			Namespace: nightly, SwitchedFrom: stable, UserInstalled: true, SelectorKind: domain.SelectorPointerChannel,
			Resolved: domain.Resolved{Ref: "nightly", Commit: "c9"},
		}},
		runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{nightly: {
			Ref: nightly, State: domain.ArrowStateReady,
			LastReturn: &domainRuntime.Return{ExecutionID: "run", JobID: jobID, Outcome: domainRuntime.ExecutionOutcomeSuccess},
		}},
		folders:  map[domain.Namespace]string{nightly: "saves"},
		ports:    map[domain.Namespace]string{nightly: "7777"},
		outputs:  map[domain.Namespace]string{nightly: "it ran"},
		installs: []domain.Namespace{java},
	}
}

func droppingRedis() *world {
	w := newWorld()
	w.installs = []domain.Namespace{redis}
	w.added, w.retired = []domain.Namespace{java}, []domain.Namespace{redis}
	return w
}

func TestCarryOut_EveryMoveInItsOrder(
	t *testing.T,
) {
	w := droppingRedis()
	r := w.retarget()
	job := switchJob()
	job.Retired = w.retired

	require.NoError(t, r.CarryOut(t.Context(), job))

	assert.Equal(t, []string{
		"look for apps", "install added", "run",
		"look for apps", "folder", "ports", "output", "inherit", "retarget", "remove", "retire for nightly",
		"badge nightly", "measure nightly",
	}, w.calls)
	assert.Equal(t, afterTheSwitch(), w.result())
	assert.True(t, w.names.areFree())
}

func TestRecord_CoreEndedAtAnyMove_TheNextStartGoesOn(
	t *testing.T,
) {
	moves := []string{"folder", "ports", "output", "inherit", "retarget", "remove", "retire for nightly"}
	for _, move := range moves {
		t.Run("before "+move, func(t *testing.T) {
			w := droppingRedis()
			job := switchJob()
			job.Retired = w.retired
			w.failing[move] = assert.AnError
			first := w.retarget().CarryOut(t.Context(), job)
			assert.True(t, w.names.IsTaken(stable) == (first != nil))
			w.failing = map[string]error{}

			w.names = &takenNames{}
			next := w.retarget()
			require.NoError(t, next.Hold(t.Context(), job))
			require.NoError(t, next.Record(t.Context(), job))

			assert.Equal(t, afterTheSwitch(), w.result())
			assert.True(t, w.names.areFree())
		})
	}
}

func TestRecord_Again_ChangesNothing(
	t *testing.T,
) {
	w := droppingRedis()
	r := w.retarget()
	job := switchJob()
	job.Retired = w.retired
	require.NoError(t, r.CarryOut(t.Context(), job))

	require.NoError(t, r.Record(t.Context(), job))

	assert.Equal(t, afterTheSwitch(), w.result())
}

func TestRecord_ADependencyThatCannotGo_IsLeftToTheNextStart(
	t *testing.T,
) {
	w := droppingRedis()
	w.cannotGo = []domain.Namespace{redis}
	job := switchJob()
	job.Retired = w.retired

	require.NoError(t, w.retarget().CarryOut(t.Context(), job))

	assert.Equal(t, &domainRuntime.DepSyncInfo{LeftDeps: []domain.Namespace{redis}}, w.runtimes[nightly].PendingDepSync)
	assert.Equal(t, []domain.Namespace{redis, java}, w.installs)
}

func TestRecord_TheVersionCannotBeRead_NothingMoves(
	t *testing.T,
) {
	w := droppingRedis()
	w.failing["fetch"] = assert.AnError

	require.ErrorIs(t, w.retarget().Record(t.Context(), switchJob()), assert.AnError)

	assert.Empty(t, w.calls)
	assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
}
