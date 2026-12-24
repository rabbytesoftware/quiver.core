package extension

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

	require.ErrorIs(t, family.remove(t.Context(), family.extensions()), assert.AnError)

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
			&RemovalError{maps, []domain.Namespace{}, &stepError{"exit status 1"}},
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
			nil, &RemovalError{idle, []domain.Namespace{}, apperrors.ErrDownloadAlreadyInstalling},
		},
		{
			"another arrow needs the last one, so none goes",
			func(family *family) { family.needing = map[domain.Namespace][]domain.Namespace{skins: {maps, app}} },
			nil,
			&RemovalError{skins, []domain.Namespace{}, apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, []domain.Namespace{app})},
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
			"the parent cannot leave",
			func(family *family) { family.errors["leave"] = assert.AnError },
			[]string{uninstallMaps, uninstallSkins, "leave"},
			assert.AnError,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			tc.change(family)

			err := family.remove(t.Context(), family.extensions())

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

			err := family.remove(t.Context(), family.extensions())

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
	extensions := family.extensions()
	ctx, goAway := context.WithCancel(t.Context())
	answer := make(chan error, 1)
	go func() { answer <- family.remove(ctx, extensions) }()
	require.Equal(t, maps, <-family.awaited)

	goAway()
	require.ErrorIs(t, <-answer, context.Canceled)
	close(finish)

	require.NoError(t, extensions.Drain(t.Context()))
	assert.Equal(t, []string{uninstallMaps, uninstallSkins, "leave"}, family.recorded())
}

func TestRemoveWithParent_ASecondRequestWaitsForTheFirst(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		family := newFamily()
		finish := make(chan struct{})
		family.finishes[maps] = finish
		extensions := family.extensions()
		answers := make(chan error, 2)
		go func() { answers <- family.remove(t.Context(), extensions) }()
		go func() { answers <- family.remove(t.Context(), extensions) }()
		synctest.Wait()
		assert.Equal(t, []string{uninstallMaps}, family.recorded())

		close(finish)

		require.NoError(t, <-answers)
		require.NoError(t, <-answers)
		assert.Equal(t, []string{uninstallMaps, uninstallSkins, "leave", "leave"}, family.recorded())
	})
}

func TestDrain_StopsARemovalThatTakesTooLongAndStartsNoOther(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		family := newFamily()
		family.finishes[maps] = make(chan struct{})
		extensions := family.extensions()
		answer := make(chan error, 1)
		go func() { answer <- family.remove(t.Context(), extensions) }()
		<-family.awaited
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		drained := extensions.Drain(ctx)

		require.ErrorIs(t, drained, context.DeadlineExceeded)
		require.ErrorIs(t, <-answer, context.Canceled)
		require.ErrorIs(t, family.remove(t.Context(), extensions), apperrors.ErrInterrupted)
		assert.Equal(t, []string{uninstallMaps}, family.recorded())
	})
}

func TestDrain_ReportsARemovalThatDoesNotEnd(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		family := newFamily()
		extensions := family.extensions()
		deaf := make(chan struct{})
		leaving := make(chan struct{})
		answer := make(chan error, 1)
		leave := func(context.Context) error {
			close(leaving)
			<-deaf
			return nil
		}
		go func() { answer <- extensions.RemoveWithParent(t.Context(), server, family.mayGo, leave) }()
		<-leaving
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		require.ErrorIs(t, extensions.Drain(ctx), context.DeadlineExceeded)

		close(deaf)
		require.NoError(t, <-answer)
	})
}
