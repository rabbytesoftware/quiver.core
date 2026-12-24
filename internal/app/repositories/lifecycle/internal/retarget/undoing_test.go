package retarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRestore_TakesBackWhatWasInstalledOnlyForIt(
	t *testing.T,
) {
	w := droppingRedis()
	w.kept[stable] = w.newest
	w.installs = append(w.installs, java)
	r := w.retarget()
	require.NoError(t, r.Hold(t.Context(), switchJob()))

	require.NoError(t, r.Restore(t.Context(), switchJob()))

	assert.Equal(t, []domain.Namespace{redis}, w.installs)
	assert.Equal(t, []string{"end runs", "retire for stable", "badge stable"}, w.calls)
	assert.True(t, w.names.areFree())
}

func TestRestore_TheManifestsAreGone_LetsTheNamesGo(
	t *testing.T,
) {
	w := newWorld()
	w.failing["fetch"] = assert.AnError
	r := w.retarget()
	require.NoError(t, r.Hold(t.Context(), switchJob()))

	require.NoError(t, r.Restore(t.Context(), switchJob()))

	assert.Equal(t, []string{"end runs", "badge stable"}, w.calls)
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

	err := r.CarryOut(t.Context(), switchJob())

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

	require.NoError(t, r.CarryOut(t.Context(), job))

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

			err := r.CarryOut(t.Context(), switchJob())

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

	err := r.CarryOut(t.Context(), switchJob())

	require.ErrorIs(t, err, downloadjob.ErrCancelled)
	assert.Equal(t, []string{"end runs"}, w.calls)
	assert.True(t, w.names.areFree())
}

func TestRestore_WhatStaysCannotBeWrittenDown_LetsTheNamesGo(
	t *testing.T,
) {
	w := droppingRedis()
	w.kept[stable] = w.newest
	w.cannotGo = []domain.Namespace{java}
	w.failing["settle"] = assert.AnError
	r := w.retarget()
	require.NoError(t, r.Hold(t.Context(), switchJob()))

	require.NoError(t, r.Restore(t.Context(), switchJob()))

	assert.True(t, w.names.areFree())
}
