package switching_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestSwitcher_Switch_Installed_TheNameThenTheUpdate(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated} {
		t.Run(string(state), func(t *testing.T) {
			w := newWorld(state)

			w.begins(t)

			assert.Equal(t, []string{
				"save nightly", "move to nightly", "finish removals", "inherit nightly",
				"forget stable", "remove stable", "update nightly to nightly",
			}, w.calls)
			want := installedRow()
			want.Namespace, want.SelectorKind, want.Available = nightly, domain.SelectorPointerChannel, nil
			assert.Equal(t, map[domain.Namespace]domain.Arrow{nightly: want}, w.rows)
			assert.Equal(t, map[domain.Namespace]string{nightly: "mine"}, w.files)
			assert.Equal(t, map[string]string{"PLACE": "sea"}, w.asked)
			assert.False(t, w.commits.InFlight(stable))
		})
	}
}

func TestSwitcher_Switch_TheLastRunGoesAlongWithoutItsPorts(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.fails["forget stable"] = errBroken
	before := w.runtimes[stable]

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, errBroken)
	assert.Equal(t, map[string]string{"GREETING": "ahoy"}, w.runtimes[nightly].LastReturn.Variables)
	assert.Equal(t, map[string]string{"GREETING": "ahoy", "api": "9310"}, before.LastReturn.Variables)
}

func TestSwitcher_Switch_NeverRan_HasNoLastRunToTake(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.runtimes[stable] = domainRuntime.ArrowRuntime{Ref: stable, State: domain.ArrowStateReady}

	w.begins(t)

	assert.Contains(t, w.calls, "inherit nightly")
}

func TestSwitcher_Ended_Succeeded_KeepsTheNewName(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.begins(t)
	w.ends(domainRuntime.ExecutionOutcomeSuccess)

	assert.False(t, w.switcher.Ended(t.Context(), nightly, true))
	assert.False(t, w.switcher.Ended(t.Context(), nightly, false))

	assert.Contains(t, w.rows, nightly)
	assert.NotContains(t, w.rows, stable)
}

func TestSwitcher_Ended_Failed_BringsTheOldNameBack(
	t *testing.T,
) {
	known := domain.Arrow{Namespace: nightly, Readme: "from the library"}
	testCases := []struct {
		name  string
		known *domain.Arrow
	}{
		{name: "the new name was not there"},
		{name: "the new name was in the library", known: &known},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(domain.ArrowStateOutdated)
			if tc.known != nil {
				w.rows[nightly] = known
			}
			rows, files := w.snapshot()
			w.begins(t)
			w.ends(domainRuntime.ExecutionOutcomeFailed)

			assert.True(t, w.switcher.Ended(t.Context(), nightly, false))

			assert.Equal(t, rows, w.rows)
			assert.Equal(t, files, w.files)
			assert.NotContains(t, w.runtimes, nightly)
			assert.Equal(t, domain.MethodUpdate, w.runtimes[stable].LastReturn.Method)
			assert.Equal(t, "badge stable", w.calls[len(w.calls)-1])
		})
	}
}

func TestSwitcher_Switch_TheUpdateDoesNotBegin_BringsTheOldNameBack(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	rows, files := w.snapshot()
	w.fails["update nightly to nightly"] = apperrors.ErrFetchFailed

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, apperrors.ErrFetchFailed)
	assert.Equal(t, rows, w.rows)
	assert.Equal(t, files, w.files)
	assert.Equal(t, domain.ArrowStateReady, w.runtimes[stable].State)
	assert.Equal(t, "ahoy", w.runtimes[stable].LastReturn.Variables["GREETING"])
}

func TestSwitcher_Ended_CannotGoBack_KeepsTheNewName(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(w *world)
	}{
		{name: "the person runs it", arrange: func(w *world) {
			w.runtimes[nightly] = domainRuntime.ArrowRuntime{Ref: nightly, State: domain.ArrowStateRunning}
		}},
		{name: "its state can't be read", arrange: failing("state nightly", errBroken)},
		{name: "the old name was installed meanwhile", arrange: func(w *world) {
			w.rows[stable] = installedRow()
			w.runtimes[stable] = ranOnce(stable, domain.ArrowStateReady)
		}},
		{name: "the old row can't be written", arrange: failing("save stable", errBroken)},
		{name: "a program holds the folder", arrange: failing("move to stable", apperrors.ErrFolderInUse)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.begins(t)
			w.ends(domainRuntime.ExecutionOutcomeFailed)
			tc.arrange(w)

			assert.False(t, w.switcher.Ended(t.Context(), nightly, false))

			assert.Contains(t, w.rows, nightly)
			assert.Equal(t, "mine", w.files[nightly])
		})
	}
}

func TestSwitcher_Ended_StillUpdating_WaitsForTheEnd(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.begins(t)

	assert.False(t, w.switcher.Ended(t.Context(), nightly, false))
	w.ends(domainRuntime.ExecutionOutcomeFailed)
	assert.True(t, w.switcher.Ended(t.Context(), nightly, false))

	assert.Contains(t, w.rows, stable)
}

func TestSwitcher_Ended_AnOrdinaryUpdate_IsNoneOfItsBusiness(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)

	assert.False(t, w.switcher.Ended(t.Context(), stable, false))

	assert.Empty(t, w.calls)
}

func TestSwitcher_Switch_CoreEndsAfterAStep_AskingAgainFinishes(
	t *testing.T,
) {
	for _, next := range []string{"move to nightly", "inherit nightly", "forget stable", "remove stable"} {
		t.Run("before "+next, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.fails[next] = errBroken
			if next == "move to nightly" {
				w.fails["remove nightly"] = errBroken
			}
			_, _, err := w.ask(t.Context(), "nightly", nil)
			require.ErrorIs(t, err, errBroken)
			clear(w.fails)
			w.restart()

			w.begins(t)

			assert.NotContains(t, w.rows, stable)
			assert.NotContains(t, w.runtimes, stable)
			assert.Equal(t, map[domain.Namespace]string{nightly: "mine"}, w.files)
			assert.Equal(t, oldRelease, w.rows[nightly].Resolved)
		})
	}
}

func TestSwitcher_Switch_NothingInstalled_OnlyExchangesTheRows(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{"", domain.ArrowStateAbsent, domain.ArrowStateRemoved} {
		t.Run("state "+string(state), func(t *testing.T) {
			w := newWorld(state)

			row, updating, err := w.ask(t.Context(), "nightly", nil)

			require.NoError(t, err)
			assert.Equal(t, nightly, row)
			assert.False(t, updating)
			assert.Equal(t, []string{"add nightly", "move to nightly", "forget stable", "remove stable"}, w.calls)
			assert.Equal(t, "mine", w.files[nightly])
		})
	}
}

func TestSwitcher_Switch_Refused_ChangesNothing(
	t *testing.T,
) {
	inLibrary := domain.Arrow{Namespace: nightly}
	testCases := []struct {
		name    string
		state   domain.ArrowState
		arrange func(w *world)
		want    error
	}{
		{name: "not in the library", arrange: func(w *world) { delete(w.rows, stable) }, want: apperrors.ErrNotFound},
		{name: "an update settles", arrange: func(w *world) { w.targets.Put(stable, domain.Available{}) }, want: apperrors.ErrStateViolation},
		{name: "Core shuts down", arrange: func(w *world) { _ = w.commits.Drain(context.Background()) }, want: apperrors.ErrStateViolation},
		{name: "running", state: domain.ArrowStateRunning, want: apperrors.ErrStateViolation},
		{name: "opened outside", state: domain.ArrowStateDetached, want: apperrors.ErrStateViolation},
		{name: "others need it", arrange: func(w *world) { w.needing = []domain.Namespace{"github.com/user/other@stable"} }, want: apperrors.ErrDependentsExist},
		{name: "follows it already", arrange: func(w *world) { w.offered.Namespace = stable }, want: apperrors.ErrAlreadyExists},
		{name: "the other version is installed", arrange: func(w *world) {
			w.rows[nightly], w.runtimes[nightly] = inLibrary, ranOnce(nightly, domain.ArrowStateReady)
		}, want: apperrors.ErrAlreadyExists},
		{name: "both folders have files", arrange: func(w *world) { w.rows[nightly], w.files[nightly] = inLibrary, "other" }, want: apperrors.ErrAlreadyExists},
		{name: "no target for this computer", arrange: func(w *world) { w.offered.Targets = nil }, want: apperrors.ErrPlatformNotSupported},
		{name: "the version can't be found", arrange: failing("resolve", apperrors.ErrNotFound), want: apperrors.ErrNotFound},
		{name: "the row can't be read", arrange: failing("get stable", errBroken), want: errBroken},
		{name: "the state can't be read", arrange: failing("state stable", errBroken), want: errBroken},
		{name: "the dependents can't be read", arrange: failing("dependents", errBroken), want: errBroken},
		{name: "the new name can't be read", arrange: failing("get nightly", errBroken), want: errBroken},
		{name: "the new state can't be read", arrange: func(w *world) { w.rows[nightly], w.fails["state nightly"] = inLibrary, errBroken }, want: errBroken},
		{name: "the new row can't be written", arrange: failing("save nightly", errBroken), want: errBroken},
		{name: "the new row can't be added", state: domain.ArrowStateAbsent, arrange: failing("add nightly", errBroken), want: errBroken},
		{name: "a program holds the folder", arrange: failing("move to nightly", apperrors.ErrFolderInUse), want: apperrors.ErrFolderInUse},
		{name: "a program holds the folder and the name was there", arrange: func(w *world) {
			w.rows[nightly], w.fails["move to nightly"] = inLibrary, apperrors.ErrFolderInUse
		}, want: apperrors.ErrFolderInUse},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(orReady(tc.state))
			if tc.arrange != nil {
				tc.arrange(w)
			}
			rows, files := w.snapshot()

			_, _, err := w.ask(t.Context(), "nightly", nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, rows, w.rows)
			assert.Equal(t, files, w.files)
			assert.NotContains(t, w.calls, "forget stable")
			assert.False(t, w.commits.InFlight(stable))
		})
	}
}

func orReady(
	state domain.ArrowState,
) domain.ArrowState {
	if state == "" {
		return domain.ArrowStateReady
	}
	return state
}

func failing(
	call string,
	err error,
) func(w *world) {
	return func(w *world) { w.fails[call] = err }
}

func TestSwitcher_Switch_TheOldRuntimeCannotBeRead_IsAnError(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.fails["runtime stable"] = errBroken

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, errBroken)
	assert.Equal(t, "mine", w.files[nightly])
}

func TestSwitcher_Switch_RemovalsThatDoNotFinish_DoNotStopIt(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.fails["finish removals"] = errBroken

	w.begins(t)
}

func TestSwitcher_Switch_TheRowIsHeldAndTheClientLeaves_ChangesNothing(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	release, err := w.targets.Open(t.Context(), stable)
	require.NoError(t, err)
	defer release()
	ctx, leave := context.WithCancel(t.Context())
	leave()

	_, _, err = w.ask(ctx, "nightly", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, w.calls)
}

func TestSwitcher_Switch_CoreEndsWhileTheUpdateBegins_BringsTheOldNameBack(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	rows, files := w.snapshot()
	ctx, end := context.WithCancel(t.Context())
	w.onUpdate = end
	w.fails["update nightly to nightly"] = context.Canceled

	_, _, err := w.ask(ctx, "nightly", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, rows, w.rows)
	assert.Equal(t, files, w.files)
}
