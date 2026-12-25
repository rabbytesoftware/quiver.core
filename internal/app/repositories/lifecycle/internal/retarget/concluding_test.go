package retarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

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

func TestRecord_ItWaitedBeforeCoreEndedAndAMoveFailed_TheRetryLendsNothing(
	t *testing.T,
) {
	w := droppingRedis()
	r := w.retarget()
	require.NoError(t, r.CarryOut(t.Context(), switchJob()))
	w.names = &takenNames{}
	r = w.retarget()
	job := switchJob()
	job.WaitingFor = stable
	require.NoError(t, r.Hold(t.Context(), job))
	w.failing["ports"] = assert.AnError
	require.ErrorIs(t, r.Record(t.Context(), job), assert.AnError)
	w.failing, w.calls = map[string]error{}, nil
	w.onCall = func(string) { assert.Empty(t, w.names.lent) }

	require.NoError(t, r.Record(t.Context(), switchJob()))

	assert.NotContains(t, w.calls, "await rest")
	assert.True(t, w.names.areFree())
}
