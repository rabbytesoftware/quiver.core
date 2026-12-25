package moving_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
	redis   = domain.Namespace("github.com/user/redis@v7")
)

type library struct {
	rows    map[domain.Namespace]domain.Namespace
	places  map[string]domain.Namespace
	moved   map[domain.Namespace]domain.Namespace
	failing map[string]error
	pending *domainRuntime.DepSyncInfo
	calls   []string
	held    []domain.Namespace
	states  map[domain.Namespace]domain.ArrowState
	onHold  func()
	linked  domain.Namespace
}

func newLibrary() *library {
	return &library{
		rows:    map[domain.Namespace]domain.Namespace{stable: ""},
		places:  map[string]domain.Namespace{"folder": stable, "ports": stable, "output": stable, "state": stable},
		failing: map[string]error{},
		linked:  stable,
	}
}

func (l *library) moving() moving.Moving {
	return moving.New(l, l, l, l, l)
}

func (l *library) RenameLinked(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := l.failing["links"]; err != nil {
		return err
	}
	if _, isListed := l.rows[to]; isListed && l.linked == from {
		l.linked = to
	}
	return nil
}

func (l *library) carry(
	what string,
	from domain.Namespace,
	to domain.Namespace,
) error {
	l.calls = append(l.calls, what+" "+from.Ref()+" "+to.Ref())
	if err := l.failing[what+" to "+to.Ref()]; err != nil {
		return err
	}
	if l.places[what] == from {
		l.places[what] = to
	}
	return nil
}

func (l *library) Rehome(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
	_ func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	return l.carry("folder", from, to)
}

func (l *library) MovedFolders() (map[domain.Namespace]domain.Namespace, error) {
	return l.moved, l.failing["moved folders"]
}

func (l *library) Reassign(
	_ context.Context,
	from string,
	to string,
) error {
	return l.carry("ports", domain.Namespace(from), domain.Namespace(to))
}

func (l *library) RenameOutput(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	return l.carry("output", from, to)
}

func (l *library) Inherit(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	return l.carry("state", from, to)
}

func (l *library) SettleDepSync(
	_ context.Context,
	_ domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) error {
	l.pending = &pending
	return l.failing["settle"]
}

func (l *library) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if err := l.failing["get "+ns.Ref()]; err != nil {
		return nil, err
	}
	previous, isListed := l.rows[ns]
	if !isListed {
		return nil, apperrors.ErrNotFound
	}
	return &domain.Arrow{Namespace: ns, SwitchedFrom: previous}, nil
}

func (l *library) ListRows(
	context.Context,
) ([]domain.Namespace, error) {
	rows := make([]domain.Namespace, 0, len(l.rows))
	for ns := range l.rows {
		rows = append(rows, ns)
	}
	return rows, l.failing["list"]
}

func (l *library) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return l.states[ns], l.failing["state of "+ns.Ref()]
}

func (l *library) ReleaseName(
	_ context.Context,
	ns domain.Namespace,
) error {
	for to, from := range l.rows {
		if from == ns {
			l.rows[to] = ""
		}
	}
	return nil
}

func (l *library) Retarget(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
	_ models.Release,
) error {
	if err := l.failing["row"]; err != nil {
		return err
	}
	l.rows[to] = from
	return nil
}

func (l *library) Remove(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := l.failing["remove"]; err != nil {
		return err
	}
	if _, isListed := l.rows[ns]; !isListed {
		return apperrors.ErrNotFound
	}
	delete(l.rows, ns)
	return nil
}

func (l *library) hold(
	_ context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	l.held = append(l.held, names...)
	if l.onHold != nil {
		l.onHold()
	}
	return func() {}, l.failing["hold"]
}

func allAt(
	ns domain.Namespace,
) map[string]domain.Namespace {
	return map[string]domain.Namespace{"folder": ns, "ports": ns, "output": ns, "state": ns}
}

func job() downloadjob.Job {
	return downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Retired: []domain.Namespace{redis}}
}

func TestGoOn_AMoveThatCanNeverPass_IsUndone(
	t *testing.T,
) {
	tests := []struct {
		name  string
		at    string
		cause error
		calls []string
	}{
		{"the folder", "folder to nightly", vault.ErrWorkDirTaken, []string{"folder stable nightly"}},
		{
			"the state", "state to nightly", apperrors.ErrAlreadyExists,
			[]string{
				"folder stable nightly", "ports stable nightly", "output stable nightly", "state stable nightly",
				"folder nightly stable", "ports nightly stable", "output nightly stable",
			},
		},
		{
			"the row", "row", apperrors.ErrAlreadyExists,
			[]string{
				"folder stable nightly", "ports stable nightly", "output stable nightly", "state stable nightly",
				"folder nightly stable", "ports nightly stable", "output nightly stable", "state nightly stable",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary()
			l.failing[tt.at] = tt.cause

			err := l.moving().GoOn(t.Context(), job(), readable)

			require.ErrorIs(t, err, tt.cause)
			_, isAbandoned := errors.AsType[*moving.AbandonedError](err)
			assert.True(t, isAbandoned)
			assert.Equal(t, tt.calls, l.calls)
			assert.Equal(t, allAt(stable), l.places)
			assert.Equal(t, map[domain.Namespace]domain.Namespace{stable: ""}, l.rows)
			assert.Equal(t, stable, l.linked)
		})
	}
}

func TestGoOn_WhatCanPassLater_IsNotGivenUp(
	t *testing.T,
) {
	tests := []struct {
		name    string
		failing map[string]error
		places  map[string]domain.Namespace
	}{
		{"a folder in use", map[string]error{"output to nightly": assert.AnError}, map[string]domain.Namespace{"folder": nightly, "ports": nightly, "output": stable, "state": stable}},
		{
			"a move that can't be undone yet",
			map[string]error{"state to nightly": apperrors.ErrAlreadyExists, "ports to stable": assert.AnError},
			map[string]domain.Namespace{"folder": stable, "ports": nightly, "output": nightly, "state": stable},
		},
		{"its extensions can't follow yet", map[string]error{"links": assert.AnError}, allAt(nightly)},
		{"the old row can't go yet", map[string]error{"remove": assert.AnError}, allAt(nightly)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary()
			l.failing = tt.failing

			err := l.moving().GoOn(t.Context(), job(), readable)

			require.Error(t, err)
			_, isAbandoned := errors.AsType[*moving.AbandonedError](err)
			assert.False(t, isAbandoned)
			assert.Equal(t, tt.places, l.places)
			l.failing = map[string]error{}
			require.NoError(t, l.moving().GoOn(t.Context(), job(), readable))
			assert.Equal(t, allAt(nightly), l.places)
			assert.Equal(t, map[domain.Namespace]domain.Namespace{nightly: stable}, l.rows)
			assert.Equal(t, nightly, l.linked)
		})
	}
}

func readable(
	context.Context,
) (models.Release, error) {
	return models.Release{}, nil
}

func unreadable(
	err error,
) func(
	ctx context.Context,
) (models.Release, error) {
	return func(context.Context) (models.Release, error) { return models.Release{}, err }
}

func TestGoOn_ResumedAndTheVersionCannotBeRead(
	t *testing.T,
) {
	type rows = map[domain.Namespace]domain.Namespace
	moved := rows{nightly: stable}
	tests := []struct {
		name    string
		rows    rows
		moved   rows
		reason  error
		failing string
		place   domain.Namespace
		want    rows
		isOver  bool
	}{
		{"the new row is written", rows{stable: "", nightly: stable}, moved, apperrors.ErrReleaseMoved, "", nightly, rows{nightly: stable}, true},
		{"only the folder and the state were moved", rows{stable: ""}, moved, apperrors.ErrReleaseMoved, "", stable, rows{stable: ""}, false},
		{"it can be read later", rows{stable: ""}, moved, assert.AnError, "", nightly, rows{stable: ""}, false},
		{"what was moved can't be told", rows{stable: ""}, moved, apperrors.ErrReleaseMoved, "moved folders", nightly, rows{stable: ""}, false},
		{"the new name can't be looked at", rows{stable: ""}, moved, apperrors.ErrReleaseMoved, "get nightly", nightly, rows{stable: ""}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary()
			l.rows, l.moved, l.places = tt.rows, tt.moved, allAt(nightly)
			l.failing[tt.failing] = assert.AnError

			err := l.moving().GoOn(t.Context(), job(), unreadable(tt.reason))

			assert.Equal(t, tt.isOver, err == nil)
			assert.Equal(t, allAt(tt.place), l.places)
			assert.Equal(t, tt.want, l.rows)
		})
	}
}

func TestGoOn_NothingWasMovedYet_NothingIsTakenBack(
	t *testing.T,
) {
	l := newLibrary()

	err := l.moving().GoOn(t.Context(), job(), unreadable(apperrors.ErrReleaseMoved))

	_, isAbandoned := errors.AsType[*moving.AbandonedError](err)
	assert.True(t, isAbandoned)
	assert.Empty(t, l.calls)
}

func TestSettle_OnlyWhatTheFilesMayNeedStaysOnTheRow(
	t *testing.T,
) {
	kept := []domain.Namespace{"h/u/kept@v1"}
	l := newLibrary()

	require.NoError(t, l.moving().Settle(t.Context(), stable, kept))
	assert.Equal(t, &domainRuntime.DepSyncInfo{KeptDeps: kept}, l.pending)

	l.failing["settle"] = assert.AnError
	require.ErrorIs(t, l.moving().Settle(t.Context(), stable, kept), assert.AnError)
}
