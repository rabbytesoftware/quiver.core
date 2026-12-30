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
				"move to nightly", "save nightly", "take over nightly", "forget stable",
				"remove stable", "update nightly to nightly",
			}, w.calls)
			want := installedRow()
			want.Namespace, want.SelectorKind, want.Available = nightly, domain.SelectorPointerChannel, &newRelease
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

	assert.Contains(t, w.calls, "take over nightly")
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
			assert.Equal(t, []string{"move to nightly", "add nightly", "forget stable", "remove stable"}, w.calls)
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
		{name: "the other version is installed", arrange: func(w *world) {
			w.rows[nightly], w.runtimes[nightly] = inLibrary, ranOnce(nightly, domain.ArrowStateReady)
		}, want: apperrors.ErrAlreadyExists},
		{name: "both folders have files", arrange: func(w *world) { w.rows[nightly], w.files[nightly] = inLibrary, "other" }, want: apperrors.ErrAlreadyExists},
		{name: "no target for this computer", arrange: func(w *world) { w.offered.Targets = nil }, want: apperrors.ErrPlatformNotSupported},
		{name: "the version can't be found", arrange: failing("resolve", apperrors.ErrNotFound), want: apperrors.ErrNotFound},
		{name: "the row can't be read", arrange: failing("get stable", errBroken), want: errBroken},
		{name: "the state can't be read", arrange: failing("state stable", errBroken), want: errBroken},
		{name: "the dependents can't be read", arrange: failing("dependents", errBroken), want: errBroken},
		{name: "the extensions can't be read", arrange: failing("extensions", errBroken), want: errBroken},
		{name: "the state of an extension can't be read", arrange: func(w *world) { w.placed[theme], w.fails["state v1"] = stable, errBroken }, want: errBroken},
		{name: "an extension and others need it", arrange: func(w *world) {
			w.placed[theme], w.needing = stable, []domain.Namespace{"github.com/user/other@stable"}
		}, want: apperrors.ErrDependentsExist},
		{name: "the new name can't be read", arrange: failing("get nightly", errBroken), want: errBroken},
		{name: "the new state can't be read", arrange: func(w *world) { w.rows[nightly], w.fails["state nightly"] = inLibrary, errBroken }, want: errBroken},
		{name: "the new row can't be written", arrange: failing("save nightly", errBroken), want: errBroken},
		{name: "the new row can't be added", state: domain.ArrowStateAbsent, arrange: failing("add nightly", errBroken), want: errBroken},
		{name: "a program holds the folder", arrange: failing("move to nightly", apperrors.ErrFolderInUse), want: apperrors.ErrFolderInUse},
		{name: "both are the same release", arrange: func(w *world) { w.offered.Namespace, w.offered.Resolved = stable, oldRelease }, want: apperrors.ErrAlreadyExists},
		{name: "follows it already and isn't installed", state: domain.ArrowStateAbsent, arrange: func(w *world) { w.offered.Namespace = stable }, want: apperrors.ErrAlreadyExists},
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

const theme = domain.Namespace("github.com/user/theme@v1")

func TestSwitcher_Switch_WithExtensions_TheyAreInTheNewName(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateAbsent} {
		t.Run(string(state), func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.placed[theme], w.runtimes[theme] = stable, ranOnce(theme, state)

			w.begins(t)

			assert.Equal(t, map[domain.Namespace]domain.Namespace{theme: nightly}, w.placed)
			assert.Equal(t, []string{
				"move to nightly", "save nightly", "take over nightly", "place v1 in nightly",
				"forget stable", "remove stable", "update nightly to nightly",
			}, w.calls)
		})
	}
}

func TestSwitcher_Switch_AnExtension_StaysInItsParent(
	t *testing.T,
) {
	const parent = domain.Namespace("github.com/user/parent@v3")
	w := newWorld(domain.ArrowStateReady)
	w.placed[stable] = parent

	w.begins(t)

	assert.Equal(t, parent, w.placed[nightly])
	assert.Contains(t, w.calls, "place nightly in v3")
}

func TestSwitcher_Switch_AnExtensionIsBusy_ChangesNothingAndNamesIt(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{
		domain.ArrowStateRunning, domain.ArrowStateDetached, domain.ArrowStateInstalling, domain.ArrowStateUpdating, domain.ArrowStateUninstalling,
	} {
		t.Run(string(state), func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.placed[theme], w.runtimes[theme] = stable, ranOnce(theme, state)

			_, _, err := w.ask(t.Context(), "nightly", nil)

			require.ErrorIs(t, err, apperrors.ErrStateViolation)
			_, _, detail := apperrors.Describe(err)
			assert.Equal(t, map[string]any{"namespaces": []string{theme.String()}}, detail)
			assert.Empty(t, w.calls)
		})
	}
}

func TestSwitcher_Switch_AnExtensionCannotBeMoved_AskingAgainFinishes(
	t *testing.T,
) {
	const parent = domain.Namespace("github.com/user/parent@v3")
	for _, broken := range []string{"parent", "place v1 in nightly", "place nightly in v3"} {
		t.Run(broken, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.placed[theme], w.placed[stable] = stable, parent
			w.fails[broken] = errBroken
			_, _, err := w.ask(t.Context(), "nightly", nil)
			require.ErrorIs(t, err, errBroken)
			assert.NotContains(t, w.calls, "forget stable")
			clear(w.fails)

			w.begins(t)

			assert.Equal(t, nightly, w.placed[theme])
			assert.Equal(t, parent, w.placed[nightly])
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

func TestSwitcher_Switch_TheUpdateDoesNotBegin_TheOldVersionHasTheNewName(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.fails["update nightly to nightly"] = apperrors.ErrFetchFailed

	row, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, apperrors.ErrFetchFailed)
	assert.Equal(t, nightly, row)
	assert.Equal(t, oldRelease, w.rows[nightly].Resolved)
	assert.Equal(t, domain.ArrowStateReady, w.runtimes[nightly].State)
	assert.Equal(t, "mine", w.files[nightly])
	assert.NotContains(t, w.rows, stable)
}

func TestSwitcher_Switch_ToTheSelectorItHas_OnlyUpdates(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.offered.Namespace = stable
	w.needing = []domain.Namespace{"github.com/user/other@stable"}

	row, updating, err := w.ask(t.Context(), "stable", nil)

	require.NoError(t, err)
	assert.Equal(t, stable, row)
	assert.True(t, updating)
	assert.Equal(t, []string{"update stable to nightly"}, w.calls)
}

func TestSwitcher_Switch_CoreEndsBeforeAStep_AskingAgainFinishes(
	t *testing.T,
) {
	testCases := []struct {
		next     string
		updating bool
	}{
		{next: "save nightly", updating: true},
		{next: "take over nightly", updating: true},
		{next: "forget stable", updating: true},
		{next: "remove stable"},
	}
	for _, tc := range testCases {
		t.Run(tc.next, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.fails[tc.next], w.fails["move to stable"] = errBroken, errBroken
			_, _, err := w.ask(t.Context(), "nightly", nil)
			require.ErrorIs(t, err, errBroken)
			clear(w.fails)
			w.restart()

			row, updating, err := w.ask(t.Context(), "nightly", nil)

			require.NoError(t, err)
			assert.Equal(t, nightly, row)
			assert.Equal(t, tc.updating, updating)
			assert.NotContains(t, w.rows, stable)
			assert.NotContains(t, w.runtimes, stable)
			assert.Equal(t, map[domain.Namespace]string{nightly: "mine"}, w.files)
			assert.Equal(t, oldRelease, w.rows[nightly].Resolved)
		})
	}
}

func openedByHand(
	row domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	row.State, row.Execution = domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute, PID: 7}
	return row
}

func TestSwitcher_Switch_AnAppOpenedByHand_IsLetGo(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(w *world)
	}{
		{name: "it was seen before", arrange: func(w *world) { w.runtimes[stable] = openedByHand(w.runtimes[stable]) }},
		{name: "it is seen under its old name while the row is renamed", arrange: func(w *world) {
			w.onSave = func() { w.runtimes[stable] = openedByHand(w.runtimes[stable]) }
		}},
		{name: "it is seen under the new name of a switch that broke off", arrange: func(w *world) {
			w.rows[nightly], w.runtimes[nightly] = installedRow(), openedByHand(ranOnce(nightly, ""))
			delete(w.files, stable)
			w.files[nightly] = "mine"
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			tc.arrange(w)

			w.begins(t)

			assert.NotContains(t, w.runtimes, stable)
			assert.NotContains(t, w.rows, stable)
			assert.Equal(t, "mine", w.files[nightly])
		})
	}
}

func TestSwitcher_Switch_AParentAndItsExtensionOpenedByHand_AreAtRest(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.placed[theme] = stable
	w.runtimes[stable] = openedByHand(w.runtimes[stable])
	w.runtimes[theme] = openedByHand(ranOnce(theme, ""))

	w.begins(t)

	assert.Equal(t, map[domain.Namespace]domain.Namespace{theme: nightly}, w.placed)
}

func TestSwitcher_Switch_WhatSettlesLandsWhileItWaits_Begins(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		begin  func(w *world)
		settle func(w *world)
	}{
		{
			name:   "an update that ended",
			begin:  func(w *world) { w.targets.Put(stable, domain.Available{}) },
			settle: func(w *world) { w.targets.Take(stable) },
		},
		{
			name:   "a commit in flight",
			begin:  func(w *world) { w.commits.Begin(stable) },
			settle: func(w *world) { w.commits.Done(stable) },
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			tc.begin(w)
			w.settle = func() { tc.settle(w) }

			w.begins(t)

			assert.NotContains(t, w.rows, stable)
			assert.False(t, w.commits.InFlight(stable))
		})
	}
}
