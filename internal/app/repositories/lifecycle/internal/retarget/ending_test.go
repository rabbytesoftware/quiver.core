package retarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func TestRestore_TakesBackWhatWasInstalledOnlyForIt(
	t *testing.T,
) {
	w := droppingRedis()
	w.installs = append(w.installs, java)
	w.runtimes[stable].PendingDepSync = &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{java}}
	r := w.retarget()
	require.NoError(t, r.Hold(t.Context(), switchJob()))

	require.NoError(t, r.Restore(t.Context(), switchJob()))

	assert.Equal(t, []domain.Namespace{redis}, w.installs)
	assert.Equal(t, []string{"end runs", "retire for stable", "badge stable"}, w.calls)
	assert.True(t, w.names.areFree())
}

func TestRestore_TheVersionCannotBeReadAnyMore_StillKnowsWhatItAdded(
	t *testing.T,
) {
	w := droppingRedis()
	w.installs = append(w.installs, java)
	w.runtimes[stable].PendingDepSync = &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{java}}
	w.failing["fetch"] = assert.AnError
	r := w.retarget()
	require.NoError(t, r.Hold(t.Context(), switchJob()))

	require.NoError(t, r.Restore(t.Context(), switchJob()))

	assert.Equal(t, []domain.Namespace{redis}, w.installs)
	assert.Nil(t, w.runtimes[stable].PendingDepSync)
	assert.True(t, w.names.areFree())
}

func TestCancel_WhileItsStepsRun_EndsThemAndTakesBackWhatItAdded(
	t *testing.T,
) {
	w := droppingRedis()
	r := w.retarget()
	assert.False(t, r.Cancel(jobID))
	w.onCall = func(call string) {
		if call == "run" {
			assert.True(t, r.Cancel(jobID))
		}
	}
	w.outcome = domainRuntime.ExecutionOutcomeCancelled

	err := switchOver(t, r, switchJob())

	require.ErrorIs(t, err, downloadjob.ErrCancelled)
	assert.Contains(t, w.calls, "end runs")
	assert.False(t, w.names.areFree(), "the job isn't over yet")
	require.NoError(t, r.Restore(t.Context(), switchJob()))
	assert.Equal(t, []domain.Namespace{redis}, w.installs)
	assert.NotNil(t, w.rows[stable])
	assert.True(t, w.names.areFree())
	assert.False(t, r.Cancel(jobID))
}

func TestCancel_AfterTheStepsEndedWell_ComesTooLate(
	t *testing.T,
) {
	w := droppingRedis()
	r := w.retarget()
	job := switchJob()
	job.Retired = w.retired
	w.onCall = func(call string) {
		if call == "folder" {
			assert.False(t, r.Cancel(jobID))
		}
	}

	require.NoError(t, switchOver(t, r, job))

	assert.Equal(t, afterTheSwitch(), w.result())
}

func TestCancel_WhatIsWrittenByThen_Decides(
	t *testing.T,
) {
	tests := []struct {
		name    string
		outcome domainRuntime.ExecutionOutcome
		failing string
		want    error
		moved   bool
	}{
		{"the steps ended well in the same moment", domainRuntime.ExecutionOutcomeSuccess, "", nil, true},
		{"the run doesn't end", domainRuntime.ExecutionOutcomeCancelled, "end runs", assert.AnError, false},
		{"its end can't be read", domainRuntime.ExecutionOutcomeCancelled, "runtime", assert.AnError, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			r := w.retarget()
			w.outcome = domainRuntime.ExecutionOutcomeCancelled
			w.onCall = reacting(map[string]func(){"run": cancelling(r), "end runs": w.ending(tt.outcome, tt.failing, tt.want)})

			err := switchOver(t, r, switchJob())

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.moved, w.rows[nightly] != nil)
		})
	}
}

func cancelling(
	r *retarget,
) func() {
	return func() { r.Cancel(jobID) }
}

func (w *world) ending(
	outcome domainRuntime.ExecutionOutcome,
	failing string,
	err error,
) func() {
	return func() {
		w.runtimes[stable].LastReturn.Outcome = outcome
		w.failing[failing] = err
	}
}

func reacting(
	reactions map[string]func(),
) func(
	call string,
) {
	return func(call string) {
		if react := reactions[call]; react != nil {
			react()
		}
	}
}

func TestRestore_UntilItIsKnownHowItEnded_NothingIsUndone(
	t *testing.T,
) {
	for _, failing := range []string{"end runs", "runtime", ""} {
		t.Run(failing, func(t *testing.T) {
			w := newWorld()
			w.failing[failing] = assert.AnError
			w.runtimes[stable].LastReturn = &domainRuntime.Return{JobID: jobID, Outcome: domainRuntime.ExecutionOutcomeSuccess}
			r := w.retarget()
			require.NoError(t, r.Hold(t.Context(), switchJob()))

			require.Error(t, r.Restore(t.Context(), switchJob()))

			assert.False(t, w.names.areFree())
		})
	}
}

func TestCancel_WhileItWaitsForTheNames_EndsIt(
	t *testing.T,
) {
	w := newWorld()
	r := w.retarget()
	w.names.onTake = cancelling(r)

	err := switchOver(t, r, switchJob())

	require.ErrorIs(t, err, downloadjob.ErrCancelled)
	assert.Equal(t, []string{"end runs"}, w.calls)
	assert.True(t, w.names.areFree())
}

func TestRestore_WhatStaysCannotBeWrittenDown_LetsTheNamesGo(
	t *testing.T,
) {
	w := droppingRedis()
	w.runtimes[stable].PendingDepSync = &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{java}}
	w.cannotGo = []domain.Namespace{java}
	w.failing["settle"] = assert.AnError
	r := w.retarget()
	require.NoError(t, r.Hold(t.Context(), switchJob()))

	require.NoError(t, r.Restore(t.Context(), switchJob()))

	assert.True(t, w.names.areFree())
}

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

	require.NoError(t, switchOver(t, r, job))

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
			first := switchOver(t, w.retarget(), job)
			assert.True(t, w.names.holds(stable) == (first != nil))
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
	require.NoError(t, switchOver(t, r, job))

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

	require.NoError(t, switchOver(t, w.retarget(), job))

	assert.Equal(t, &domainRuntime.DepSyncInfo{LeftDeps: []domain.Namespace{redis}}, w.runtimes[nightly].PendingDepSync)
	assert.Equal(t, []domain.Namespace{redis, java}, w.installs)
}

func TestRecord_TheVersionCannotBeRead_NothingMoves(
	t *testing.T,
) {
	w := droppingRedis()
	w.failing["fetch"] = assert.AnError

	require.ErrorIs(t, w.retarget().Record(t.Context(), switchJob()), assert.AnError)

	assert.Equal(t, []string{"look for apps"}, w.calls)
	assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
}

func TestRecord_WhatIsOnlyNice_DoesNotFailIt(
	t *testing.T,
) {
	w := newWorld()
	w.failing = map[string]error{"badge nightly": assert.AnError, "measure nightly": assert.AnError}

	assert.NoError(t, switchOver(t, w.retarget(), switchJob()))
}

func TestRecord_AMoveThatCanNeverPass_LeavesTheFilesWhatTheyNeed(
	t *testing.T,
) {
	for move, cause := range map[string]error{"folder": vault.ErrWorkDirTaken, "retarget": apperrors.ErrAlreadyExists} {
		t.Run(move, func(t *testing.T) {
			w := droppingRedis()
			w.failing[move] = cause

			err := switchOver(t, w.retarget(), switchJob())

			require.ErrorIs(t, err, cause)
			assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
			assert.Equal(t, []domain.Namespace{redis, java}, w.installs)
			assert.Equal(t, &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{java}}, w.runtimes[stable].PendingDepSync)
			assert.NotNil(t, w.rows[stable])
			assert.True(t, w.names.areFree())
		})
	}
}

func TestCarryOut_OneThatIsLeft_IsTakenAtTheNextStart(
	t *testing.T,
) {
	w := droppingRedis()
	w.outcome, w.cannotGo = domainRuntime.ExecutionOutcomeFailed, []domain.Namespace{java}
	w.runtimes[stable].PendingDepSync = &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{redis}}

	require.ErrorIs(t, switchOver(t, w.retarget(), switchJob()), apperrors.ErrStepFailed)

	assert.Equal(t, &domainRuntime.DepSyncInfo{
		KeptDeps: []domain.Namespace{redis}, LeftDeps: []domain.Namespace{java},
	}, w.runtimes[stable].PendingDepSync)
}

func TestCarryOut_NotNeededAnyMoreAtItsEnd_Goes(
	t *testing.T,
) {
	tests := []struct {
		name    string
		outcome domainRuntime.ExecutionOutcome
		want    string
		err     error
	}{
		{"under its new name", domainRuntime.ExecutionOutcomeSuccess, "take nightly", nil},
		{"under its old name", domainRuntime.ExecutionOutcomeFailed, "take stable", apperrors.ErrStepFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			w.isNeeded, w.outcome = true, tt.outcome
			r := w.retarget()
			job, _, err := r.Plan(t.Context(), switchJob())
			require.NoError(t, err)
			areFree := true
			w.onCall = w.freeAt(tt.want, &areFree)

			assert.ErrorIs(t, switchOver(t, r, job), tt.err)

			assert.True(t, areFree)
			assert.Contains(t, w.calls, tt.want)
		})
	}
}

func TestCarryOut_WhatItAddsCannotBeWrittenDown_InstallsNothing(
	t *testing.T,
) {
	w := droppingRedis()
	w.failing["settle"] = assert.AnError

	require.ErrorIs(t, switchOver(t, w.retarget(), switchJob()), assert.AnError)

	assert.Equal(t, []domain.Namespace{redis}, w.installs)
	assert.True(t, w.names.areFree())
}

func TestRecord_TheAppIsOpen_WaitsAndLetsThePersonStopIt(
	t *testing.T,
) {
	w := droppingRedis()
	job := switchJob()
	job.Retired = w.retired
	r := w.retarget()
	require.NoError(t, r.CarryOut(t.Context(), job))
	w.runtimes[stable].State = domain.ArrowStateRunning
	w.calls = nil
	w.onCall = reacting(map[string]func(){"await rest": func() {
		assert.Equal(t, []domain.Namespace{stable}, w.names.lent)
		assert.Equal(t, stable, w.waitsFor)
		assert.True(t, w.names.holds(nightly))
		assert.Empty(t, w.left, "the app is followed while it runs")
		assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
	}, "folder": func() {
		assert.Equal(t, job.Names(), w.left)
		assert.Empty(t, w.waitsFor)
	}})

	require.NoError(t, r.Record(t.Context(), job))

	assert.Equal(t, []string{"look for apps", "await rest", "look for apps", "folder"}, w.calls[:4])
	assert.Equal(t, afterTheSwitch(), w.result())
	assert.Empty(t, w.left)
	assert.True(t, w.names.areFree())
}

func TestRecord_WhetherItRunsCannotBeTold_NothingMoves(
	t *testing.T,
) {
	for _, failing := range []string{"rest", "await closing", "await rest"} {
		w := newWorld()
		w.runtimes[stable].State = domain.ArrowStateRunning
		w.failing[failing] = assert.AnError

		require.ErrorIs(t, w.retarget().Record(t.Context(), switchJob()), assert.AnError, failing)

		assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
		assert.Empty(t, w.left)
	}
}

func TestRecord_TheStateIsRefused_TheMovesAreTakenBackAndTriedAgain(
	t *testing.T,
) {
	w := droppingRedis()
	job := switchJob()
	job.Retired = w.retired
	r := w.retarget()
	require.NoError(t, r.CarryOut(t.Context(), job))
	w.failing["inherit"] = apperrors.ErrStateViolation

	require.ErrorIs(t, r.Record(t.Context(), job), apperrors.ErrStateViolation)
	assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
	assert.Equal(t, map[domain.Namespace]string{stable: "7777"}, w.ports)
	assert.Equal(t, map[domain.Namespace]string{stable: "it ran"}, w.outputs)
	assert.True(t, w.names.holds(stable))

	delete(w.failing, "inherit")
	require.NoError(t, r.Record(t.Context(), job))
	assert.Equal(t, afterTheSwitch(), w.result())
}

func TestRecord_TheStateIsGone_MovesNothingAndTakesBackWhatItAdded(
	t *testing.T,
) {
	w := droppingRedis()
	job := switchJob()
	job.Retired = w.retired
	r := w.retarget()
	require.NoError(t, r.CarryOut(t.Context(), job))
	require.Contains(t, w.installs, java)
	delete(w.runtimes, stable)

	err := r.Record(t.Context(), job)

	require.ErrorIs(t, err, apperrors.ErrNotFound)
	assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
	assert.NotNil(t, w.rows[stable])
	assert.Nil(t, w.rows[nightly])
	assert.Equal(t, []domain.Namespace{redis}, w.installs)
	assert.True(t, w.names.areFree())
}

func TestRecord_WhetherAStateIsLeftCannotBeTold_IsTriedAgain(
	t *testing.T,
) {
	w := droppingRedis()
	r := w.retarget()
	require.NoError(t, r.CarryOut(t.Context(), switchJob()))
	w.failing["runtime"] = assert.AnError

	require.ErrorIs(t, r.Record(t.Context(), switchJob()), assert.AnError)

	assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
	assert.True(t, w.names.holds(stable))
	delete(w.failing, "runtime")
	require.NoError(t, r.Record(t.Context(), switchJob()))
}
