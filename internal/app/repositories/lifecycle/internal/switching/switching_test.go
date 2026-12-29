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

func TestSwitcher_Switch_Installed_DoesTheStepsInOrder(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated} {
		t.Run(string(state), func(t *testing.T) {
			w := newWorld(state)
			w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)

			row, installing, err := w.ask(t.Context(), "nightly", map[string]string{"KEY": "asked"})

			require.NoError(t, err)
			assert.Equal(t, nightly, row)
			assert.True(t, installing)
			assert.Equal(t, []string{
				"add nightly", "forget nightly", "uninstall stable", "forget stable",
				"move stable nightly", "remove stable", "install nightly",
			}, w.calls)
			assert.Equal(t, map[string]string{"GREETING": "ahoy", "KEY": "asked"}, w.answers)
			assert.False(t, w.targets.Pending(nightly))
			assert.False(t, w.commits.InFlight(stable))
		})
	}
}

func TestSwitcher_Switch_WhatIsAskedWinsOverWhatWasSet(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)

	_, _, err := w.ask(t.Context(), "nightly", map[string]string{"GREETING": "hi"})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GREETING": "hi"}, w.answers)
}

func TestSwitcher_Switch_AVariableTheNewVersionDoesNotOffer_IsLeft(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.offered = runnable(nightly)
	w.offered.Variables = []domain.Variable{{Name: "GREETING"}}
	w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.NoError(t, err)
	assert.Empty(t, w.answers)
}

func TestSwitcher_Switch_NothingInstalled_OnlyExchangesTheRows(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{"", domain.ArrowStateAbsent, domain.ArrowStateRemoved} {
		t.Run("state "+string(state), func(t *testing.T) {
			w := newWorld(state)

			row, installing, err := w.ask(t.Context(), "nightly", nil)

			require.NoError(t, err)
			assert.Equal(t, nightly, row)
			assert.False(t, installing)
			assert.Equal(t, []string{"add nightly", "forget stable", "move stable nightly", "remove stable"}, w.calls)
		})
	}
}

func TestSwitcher_Switch_AVersionWithoutInstall_KeepsItsReadyRuntime(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.offered = runnable(nightly)
	w.offered.Targets = map[domain.OS]domain.Target{domain.CurrentOS(): {}}
	w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.NoError(t, err)
	assert.NotContains(t, w.calls, "forget nightly")
}

func TestSwitcher_Switch_AskedAgainAfterAnyStep_Finishes(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		state   domain.ArrowState
		inPlace domain.Namespace
	}{
		{name: "the new row was added", state: domain.ArrowStateReady, inPlace: stable},
		{name: "the old one was uninstalled", state: domain.ArrowStateAbsent, inPlace: stable},
		{name: "the folder was moved", state: domain.ArrowStateAbsent, inPlace: nightly},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(tc.state)
			w.rows[nightly] = runnable(nightly)
			w.files = map[domain.Namespace]bool{tc.inPlace: true}
			w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)

			row, _, err := w.ask(t.Context(), "nightly", nil)

			require.NoError(t, err)
			assert.Equal(t, nightly, row)
			assert.Nil(t, w.rows[stable])
			assert.Equal(t, map[domain.Namespace]bool{nightly: true}, w.files)
		})
	}
}

func TestSwitcher_Switch_Refused_ChangesNothing(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		state    domain.ArrowState
		selector string
		arrange  func(w *world)
		want     error
	}{
		{name: "not in the library", arrange: func(w *world) { delete(w.rows, stable) }, want: apperrors.ErrNotFound},
		{name: "an update settles", arrange: func(w *world) { w.targets.Put(stable, domain.Available{}) }, want: apperrors.ErrStateViolation},
		{name: "Core shuts down", arrange: func(w *world) { _ = w.commits.Drain(context.Background()) }, want: apperrors.ErrStateViolation},
		{name: "running", state: domain.ArrowStateRunning, want: apperrors.ErrStateViolation},
		{name: "opened outside", state: domain.ArrowStateDetached, want: apperrors.ErrStateViolation},
		{name: "installing", state: domain.ArrowStateInstalling, want: apperrors.ErrStateViolation},
		{name: "others need it", arrange: func(w *world) { w.needing = []domain.Namespace{"github.com/user/other@stable"} }, want: apperrors.ErrDependentsExist},
		{name: "follows it already", selector: "stable", want: apperrors.ErrAlreadyExists},
		{name: "both are installed", arrange: func(w *world) {
			w.rows[nightly], w.states[nightly] = runnable(nightly), domain.ArrowStateReady
		}, want: apperrors.ErrAlreadyExists},
		{name: "both folders have files", arrange: func(w *world) {
			w.rows[nightly], w.fails["folders"] = runnable(nightly), apperrors.ErrAlreadyExists
		}, want: apperrors.ErrAlreadyExists},
		{name: "only the other version is installed", state: domain.ArrowStateAbsent, arrange: func(w *world) {
			w.rows[nightly], w.states[nightly] = runnable(nightly), domain.ArrowStateReady
		}, want: apperrors.ErrAlreadyExists},
		{name: "the version can't be found", arrange: failing("add nightly", apperrors.ErrNotFound), want: apperrors.ErrNotFound},
		{name: "the row can't be read", arrange: failing("get stable", errBroken), want: errBroken},
		{name: "the state can't be read", arrange: failing("state stable", errBroken), want: errBroken},
		{name: "the dependents can't be read", arrange: failing("dependents", errBroken), want: errBroken},
		{name: "the new name can't be read", arrange: failing("resolve nightly", errBroken), want: errBroken},
		{name: "the new state can't be read", arrange: func(w *world) {
			w.rows[nightly], w.fails["state nightly"] = runnable(nightly), errBroken
		}, want: errBroken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(orReady(tc.state))
			if tc.arrange != nil {
				tc.arrange(w)
			}

			_, _, err := w.ask(t.Context(), orNightly(tc.selector), nil)

			require.ErrorIs(t, err, tc.want)
			assert.Subset(t, []string{"add nightly"}, w.calls)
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

func orNightly(
	selector string,
) string {
	if selector == "" {
		return "nightly"
	}
	return selector
}

func failing(
	call string,
	err error,
) func(w *world) {
	return func(w *world) { w.fails[call] = err }
}

func TestSwitcher_Switch_FailsBeforeTheOldOneIsGone_TakesTheNewRowBack(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(w *world)
		want    error
	}{
		{name: "the uninstall is refused", arrange: failing("uninstall stable", errBroken), want: errBroken},
		{name: "its end can't be heard", arrange: failing("listen", errBroken), want: errBroken},
		{name: "the uninstall fails", arrange: func(w *world) { w.endsUninstall(domainRuntime.ExecutionOutcomeFailed) }, want: apperrors.ErrStateViolation},
		{name: "a runtime can't be forgotten", arrange: failing("forget nightly", errBroken), want: errBroken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			tc.arrange(w)

			_, _, err := w.ask(t.Context(), "nightly", nil)

			require.ErrorIs(t, err, tc.want)
			assert.Nil(t, w.rows[nightly])
			assert.NotNil(t, w.rows[stable])
			assert.True(t, w.files[stable])
			assert.False(t, w.targets.Pending(nightly))
		})
	}
}

func TestSwitcher_Switch_NoTargetForThisComputer_KeepsTheOldVersion(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.offered = runnable(nightly)
	w.offered.Targets = nil

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, apperrors.ErrPlatformNotSupported)
	assert.Equal(t, []string{"add nightly", "remove nightly"}, w.calls)
}

func TestSwitcher_Switch_TheNewRowCannotBeTakenBack_StillSaysWhy(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.fails["uninstall stable"], w.fails["remove nightly"] = errBroken, apperrors.ErrStateViolation

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, errBroken)
	assert.NotNil(t, w.rows[stable])
}

func TestSwitcher_Switch_FailsAfterTheUninstall_NeverDeletesTheFolder(
	t *testing.T,
) {
	for _, step := range []string{"forget stable", "move stable nightly", "remove stable", "install nightly"} {
		t.Run(step, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			w.fails[step] = errBroken
			w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)

			_, _, err := w.ask(t.Context(), "nightly", nil)

			require.ErrorIs(t, err, errBroken)
			assert.Equal(t, step, w.calls[len(w.calls)-1])
			assert.NotNil(t, w.rows[nightly])
			assert.True(t, w.files[stable] || w.files[nightly])
		})
	}
}

func TestSwitcher_Switch_TheClientLeaves_GoesOn(
	t *testing.T,
) {
	ctx, leave := context.WithCancel(t.Context())
	w := newWorld(domain.ArrowStateReady)
	w.endsUninstall(domainRuntime.ExecutionOutcomeSuccess)
	switcher := w.switcher(&leavingAfterAdd{arrows: arrows{world: w}, leave: leave}, w)

	row, installing, err := switcher.Switch(ctx, stable, "nightly", nil)

	require.NoError(t, err)
	assert.Equal(t, nightly, row)
	assert.True(t, installing)
}

type leavingAfterAdd struct {
	arrows
	leave context.CancelFunc
}

func (l *leavingAfterAdd) Add(
	ctx context.Context,
	ns domain.Namespace,
) error {
	defer l.leave()
	return l.arrows.Add(ctx, ns)
}

func TestSwitcher_Switch_CoreEndsDuringTheUninstall_GivesUp(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	expired, cancel := context.WithCancel(t.Context())
	cancel()
	ending := &endingAtUninstall{world: w, drained: func() { _ = w.commits.Drain(expired) }}
	switcher := w.switcher(&arrows{world: w}, ending)

	_, _, err := switcher.Switch(t.Context(), stable, "nightly", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.True(t, w.files[stable])
}

type endingAtUninstall struct {
	*world
	drained func()
}

func (e *endingAtUninstall) Uninstall(
	context.Context,
	domain.Namespace,
	map[string]string,
) error {
	e.drained()
	return nil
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

func TestSwitcher_Switch_TheNewRowCannotBeReadBack_LeavesTheOldOne(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(w *world)
	}{
		{name: "its row", arrange: func(w *world) { w.unreadable = "get nightly" }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(domain.ArrowStateReady)
			tc.arrange(w)

			_, _, err := w.ask(t.Context(), "nightly", nil)

			require.ErrorIs(t, err, errBroken)
			assert.Equal(t, []string{"add nightly"}, w.calls)
			assert.True(t, w.files[stable])
		})
	}
}

func TestSwitcher_Switch_FailsWithARowThatWasThere_LeavesIt(
	t *testing.T,
) {
	w := newWorld(domain.ArrowStateReady)
	w.rows[nightly] = runnable(nightly)
	w.endsUninstall(domainRuntime.ExecutionOutcomeFailed)

	_, _, err := w.ask(t.Context(), "nightly", nil)

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.NotNil(t, w.rows[nightly])
	assert.NotNil(t, w.rows[stable])
}
