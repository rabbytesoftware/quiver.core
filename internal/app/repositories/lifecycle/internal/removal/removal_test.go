package removal

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	uninstallMaps  = "uninstall github.com/acme/maps@stable"
	stopSkins      = "stop github.com/acme/skins@stable"
	uninstallSkins = "uninstall github.com/acme/skins@stable"
)

func failedStop(
	reason string,
) domainRuntime.Return {
	return domainRuntime.Return{
		Method: domain.MethodStop, Outcome: domainRuntime.ExecutionOutcomeFailed,
		Steps: []domainRuntime.StepProgress{{Error: &reason}},
	}
}

func TestRemoveWithParent_AStopThatCannotBeAwaitedKeepsTheParent(
	t *testing.T,
) {
	family := newFamily()
	family.states[maps], family.errors["await stop"] = domain.ArrowStateRunning, assert.AnError

	require.ErrorIs(t, family.remove(t.Context(), family.removal()), assert.AnError)

	assert.NotContains(t, family.recorded(), "leave")
}

func TestRemoveWithParent_Order(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		change    func(family *family)
		wantCalls []string
		want      error
	}{
		{
			"the parent goes last",
			func(*family) {},
			[]string{uninstallMaps, uninstallSkins, "leave"},
			nil,
		},
		{
			"a parent without extensions",
			func(family *family) { family.linked = nil },
			[]string{"leave"},
			nil,
		},
		{
			"one that somebody else uninstalls is waited for",
			func(family *family) { family.states[maps] = domain.ArrowStateUninstalling },
			[]string{uninstallMaps, uninstallSkins, "leave"},
			nil,
		},
		{
			"a parent that may not go keeps every extension",
			func(family *family) { family.errors["may go"] = apperrors.ErrDependentsExist },
			nil, apperrors.ErrDependentsExist,
		},
		{
			"a parent whose job installs isn't waited for",
			func(family *family) {
				family.errors["may wait "+server.String()] = apperrors.ErrDownloadAlreadyInstalling
			},
			nil, fmt.Errorf("uninstall: %w", apperrors.ErrDownloadAlreadyInstalling),
		},
		{
			"a parent whose job already installs keeps every extension",
			func(family *family) {
				family.errors["withdraw "+server.String()] = apperrors.ErrDownloadAlreadyInstalling
			},
			nil, fmt.Errorf("uninstall: %w", apperrors.ErrDownloadAlreadyInstalling),
		},
		{
			"the first one fails",
			func(family *family) { family.reasons[maps] = "exit status 1" },
			[]string{uninstallMaps},
			&RemovalError{maps, nil, &stepError{"exit status 1"}},
		},
		{
			"the second one fails",
			func(family *family) { family.reasons[skins] = "exit status 1" },
			[]string{uninstallMaps, uninstallSkins},
			&RemovalError{skins, []domain.Namespace{maps}, &stepError{"exit status 1"}},
		},
		{
			"one that runs is stopped first",
			func(family *family) { family.states[skins] = domain.ArrowStateRunning },
			[]string{uninstallMaps, stopSkins, uninstallSkins, "leave"},
			nil,
		},
		{
			"one that runs without Core is stopped too",
			func(family *family) { family.states[skins] = domain.ArrowStateDetached },
			[]string{uninstallMaps, stopSkins, uninstallSkins, "leave"},
			nil,
		},
		{
			"one that is stopping is waited for",
			func(family *family) { family.states[skins] = domain.ArrowStateStopping },
			[]string{uninstallMaps, uninstallSkins, "leave"},
			nil,
		},
		{
			"one that cannot be stopped",
			func(family *family) {
				family.states[skins] = domain.ArrowStateRunning
				family.errors[stopSkins] = apperrors.ErrStateViolation
			},
			[]string{uninstallMaps, stopSkins},
			&RemovalError{skins, []domain.Namespace{maps}, apperrors.ErrStateViolation},
		},
		{
			"one whose stop fails",
			func(family *family) {
				family.states[skins] = domain.ArrowStateRunning
				family.stops = map[domain.Namespace]domainRuntime.Return{skins: failedStop("exit status 1")}
			},
			[]string{uninstallMaps, stopSkins},
			&RemovalError{skins, []domain.Namespace{maps}, &stepError{"exit status 1"}},
		},
		{
			"one whose job already installs",
			func(family *family) {
				family.errors["withdraw "+idle.String()] = apperrors.ErrDownloadAlreadyInstalling
			},
			nil, &RemovalError{idle, nil, apperrors.ErrDownloadAlreadyInstalling},
		},
		{
			"another arrow needs the last one, so none goes",
			func(family *family) { family.needing = map[domain.Namespace][]domain.Namespace{skins: {maps, app}} },
			nil,
			&RemovalError{skins, nil, apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, []domain.Namespace{app})},
		},
		{
			"one that another extension needs goes after it",
			func(family *family) { family.needing = map[domain.Namespace][]domain.Namespace{maps: {skins}} },
			[]string{uninstallSkins, uninstallMaps, "leave"},
			nil,
		},
		{
			"two that need each other still go",
			func(family *family) {
				family.needing = map[domain.Namespace][]domain.Namespace{maps: {skins}, skins: {maps}}
			},
			[]string{uninstallMaps, uninstallSkins, "leave"},
			nil,
		},
		{
			"the parent cannot leave after its extensions",
			func(family *family) { family.errors["leave"] = assert.AnError },
			[]string{uninstallMaps, uninstallSkins, "leave"},
			&RemovalError{server, []domain.Namespace{maps, skins}, assert.AnError},
		},
		{
			"the parent cannot leave, and it had no extensions",
			func(family *family) { family.linked, family.errors["leave"] = nil, assert.AnError },
			[]string{"leave"},
			assert.AnError,
		},
		{
			"the parent was started after the first one was gone",
			func(family *family) { family.refuseAt = map[int]error{3: apperrors.ErrStateViolation} },
			[]string{uninstallMaps},
			&RemovalError{server, []domain.Namespace{maps}, apperrors.ErrStateViolation},
		},
		{
			"one that was being installed ends before its job is cancelled",
			func(family *family) {
				family.states[idle] = domain.ArrowStateInstalling
				family.ending = map[domain.Namespace]domain.ArrowState{idle: domain.ArrowStateReady}
			},
			[]string{"uninstall github.com/acme/idle@stable", uninstallMaps, uninstallSkins, "leave"},
			nil,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			tc.change(family)

			err := family.remove(t.Context(), family.removal())

			assert.Equal(t, tc.want, err)
			assert.Equal(t, tc.wantCalls, family.recorded())
		})
	}
}

func TestRemoveWithParent_WhatCannotBeReadKeepsTheParent(
	t *testing.T,
) {
	for _, unreadable := range []string{"extensions", "state", "runtime", "await", "dependents"} {
		t.Run(unreadable, func(t *testing.T) {
			family := newFamily()
			family.errors[unreadable] = assert.AnError

			err := family.remove(t.Context(), family.removal())

			assert.ErrorIs(t, err, assert.AnError)
			assert.NotContains(t, family.recorded(), "leave")
		})
	}
}

func TestRemoveWithParent_GoesOnWithoutTheClient(
	t *testing.T,
) {
	family := newFamily()
	finish := make(chan struct{})
	family.finishes[maps] = finish
	removing := family.removal()
	ctx, goAway := context.WithCancel(t.Context())
	answer := make(chan error, 1)
	go func() { answer <- family.remove(ctx, removing) }()
	require.Equal(t, maps, <-family.awaited)

	goAway()
	require.ErrorIs(t, <-answer, context.Canceled)
	close(finish)

	require.NoError(t, removing.Drain(t.Context()))
	assert.Equal(t, []string{uninstallMaps, uninstallSkins, "leave"}, family.recorded())
}

func TestDrain_StopsARemovalThatTakesTooLongAndStartsNoOther(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		family := newFamily()
		family.finishes[maps] = make(chan struct{})
		removing := family.removal()
		answer := make(chan error, 1)
		go func() { answer <- family.remove(t.Context(), removing) }()
		<-family.awaited
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		drained := removing.Drain(ctx)

		require.ErrorIs(t, drained, context.DeadlineExceeded)
		require.ErrorIs(t, <-answer, context.Canceled)
		require.ErrorIs(t, family.remove(t.Context(), removing), apperrors.ErrInterrupted)
		assert.Equal(t, []string{uninstallMaps}, family.recorded())
	})
}

func TestDrain_ReportsARemovalThatDoesNotEnd(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		family := newFamily()
		removing := family.removal()
		deaf := make(chan struct{})
		leaving := make(chan struct{})
		answer := make(chan error, 1)
		leave := func(context.Context) error {
			close(leaving)
			<-deaf
			return nil
		}
		go func() { answer <- removing.RemoveWithParent(t.Context(), server, family.mayGo, leave) }()
		<-leaving
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		require.ErrorIs(t, removing.Drain(ctx), context.DeadlineExceeded)

		close(deaf)
		require.NoError(t, <-answer)
	})
}

func TestRetireUnneeded(
	t *testing.T,
) {
	for _, isUnneeded := range []bool{true, false} {
		family := newFamily()
		removing := family.removal()

		removing.RetireUnneeded(t.Context(), server, func(context.Context) bool { return isUnneeded }, family.leave)

		require.NoError(t, removing.Drain(t.Context()))
		assert.Equal(t, isUnneeded, len(family.recorded()) == 1)
	}
}

func TestRetireUnneeded_WaitsForTheTurnAndLooksThen(
	t *testing.T,
) {
	family, turns := newFamily(), parentturn.New(nil)
	removing := family.removalInTurn(turns)
	done, _, err := turns.TakeToUninstall(server)
	require.NoError(t, err)
	looked := make(chan struct{})
	isUnneeded := func(context.Context) bool {
		close(looked)
		return true
	}

	removing.RetireUnneeded(t.Context(), server, isUnneeded, family.leave)
	assert.Empty(t, looked)
	assert.Empty(t, family.recorded())
	done()

	<-looked
	require.NoError(t, removing.Drain(t.Context()))
	assert.Equal(t, []string{"leave"}, family.recorded())
}

func TestRetireUnneeded_AShutdownComesFirst(
	t *testing.T,
) {
	family, turns := newFamily(), parentturn.New(nil)
	removing := family.removalInTurn(turns)
	done, _, err := turns.TakeToUninstall(server)
	require.NoError(t, err)
	defer done()
	needed := func(context.Context) bool { return true }
	removing.RetireUnneeded(t.Context(), server, needed, family.leave)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.Error(t, removing.Drain(ctx))
	removing.RetireUnneeded(t.Context(), server, needed, family.leave)

	assert.Empty(t, family.recorded())
}

func TestRemoveWithParent_ASecondRequestIsRefused(
	t *testing.T,
) {
	family, finish, answer := newFamily(), make(chan struct{}), make(chan error, 1)
	family.finishes[maps] = finish
	removing := family.removal()
	go func() { answer <- family.remove(t.Context(), removing) }()
	<-family.awaited

	err := family.remove(t.Context(), removing)

	close(finish)
	require.NoError(t, <-answer)
	assert.Equal(t, fmt.Errorf("uninstall: %w", apperrors.NewFamilyBusy("uninstall", server, domain.ArrowStateUninstalling)), err)
}

func TestRemoveWithParent_AFamilyThatIsBusy(
	t *testing.T,
) {
	const olderServer = domain.Namespace("github.com/acme/server@v1.*")
	updating := func(ns domain.Namespace) error {
		return fmt.Errorf("uninstall: %w", apperrors.NewFamilyBusy("uninstall", ns, domain.ArrowStateUpdating))
	}
	testCases := []struct {
		name       string
		busy       domain.Namespace
		installing error
		linked     []domain.Namespace
		want       error
		wantCalls  []string
	}{
		{"an extension that is updating", maps, apperrors.ErrDownloadAlreadyInstalling, []domain.Namespace{maps}, updating(maps), nil},
		{"an extension whose job only waits", maps, nil, []domain.Namespace{maps}, nil, []string{uninstallMaps, "leave"}},
		{"another version of the parent", olderServer, apperrors.ErrDownloadAlreadyInstalling, []domain.Namespace{maps}, updating(olderServer), nil},
		{"another version of an arrow without extensions", olderServer, apperrors.ErrDownloadAlreadyInstalling, nil, nil, []string{"leave"}},
		{"an extension of another version", skins, nil, []domain.Namespace{maps}, updating(skins), nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked = tc.linked
			family.errors["may wait "+tc.busy.String()] = tc.installing
			turns := parentturn.New(family)
			leave, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: tc.busy, Verb: downloadjob.VerbUpdate})
			require.NoError(t, err)
			family.waiting = map[domain.Namespace]func(){tc.busy: leave}

			err = family.remove(t.Context(), family.removalInTurn(turns))

			assert.Equal(t, tc.want, err)
			assert.Equal(t, tc.wantCalls, family.recorded())
		})
	}
}

func TestRemoveWithParent_AJobThatWaitsKeepsItsPlaceWhenTheParentMayNotGo(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(family *family)
		want   error
	}{
		{"another arrow needs the extension", func(family *family) { family.needing = map[domain.Namespace][]domain.Namespace{maps: {app}} }, apperrors.ErrDependentsExist},
		{"its job begins just then", func(family *family) {
			family.errors["withdraw "+maps.String()] = apperrors.ErrDownloadAlreadyInstalling
		}, apperrors.ErrDownloadAlreadyInstalling},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			tc.change(family)
			turns := parentturn.New(family)
			leave, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: maps, Verb: downloadjob.VerbUpdate})
			require.NoError(t, err)
			defer leave()

			err = family.remove(t.Context(), family.removalInTurn(turns))

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, family.recorded())
			assert.NotContains(t, family.withdrawn, server)
		})
	}
}
