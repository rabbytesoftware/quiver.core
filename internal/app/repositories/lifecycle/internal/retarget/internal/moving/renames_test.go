package moving_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRename_CutOffAnywhere_IsFinishedAtTheNextStart(
	t *testing.T,
) {
	type rows = map[domain.Namespace]domain.Namespace
	tests := []struct {
		name   string
		rows   rows
		moved  rows
		folder domain.Namespace
		want   rows
		place  domain.Namespace
		linked domain.Namespace
	}{
		{"nothing was cut off", rows{nightly: ""}, nil, nightly, rows{nightly: ""}, nightly, stable},
		{"a rename that is long over", rows{nightly: stable}, rows{nightly: stable}, nightly, rows{nightly: stable}, nightly, stable},
		{"before the new row was written", rows{stable: ""}, rows{nightly: stable}, nightly, rows{stable: ""}, stable, stable},
		{"before the old row was removed", rows{stable: "", nightly: stable}, rows{nightly: stable}, nightly, rows{nightly: stable}, nightly, nightly},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary()
			l.rows, l.moved, l.places["folder"] = tt.rows, tt.moved, tt.folder

			l.moving().FinishRenames(t.Context(), l.hold)

			assert.Equal(t, tt.want, l.rows)
			assert.Equal(t, tt.place, l.places["folder"])
			assert.Equal(t, tt.linked, l.linked)
		})
	}
}

func TestFinishRenames_WhatCannotBeRead_StopsNoOther(
	t *testing.T,
) {
	const other, others = domain.Namespace("h/u/other@stable"), domain.Namespace("h/u/other@beta")
	l := newLibrary()
	l.rows = map[domain.Namespace]domain.Namespace{stable: "", nightly: stable, other: "", others: other}
	l.failing["get beta"] = assert.AnError

	l.moving().FinishRenames(t.Context(), l.hold)

	assert.Equal(t, map[domain.Namespace]domain.Namespace{nightly: stable, other: "", others: other}, l.rows)
}

func TestFinishRenames_Failures_ChangeNothing(
	t *testing.T,
) {
	for _, failing := range []string{"list", "moved folders", "hold", "folder to nightly", "links", "remove", "state of stable"} {
		t.Run(failing, func(t *testing.T) {
			l := newLibrary()
			l.rows[nightly] = stable
			l.failing[failing] = assert.AnError

			l.moving().FinishRenames(t.Context(), l.hold)

			assert.Equal(t, map[domain.Namespace]domain.Namespace{stable: "", nightly: stable}, l.rows)
		})
	}
}

func TestRename_ItsExtensionsFollow(
	t *testing.T,
) {
	l := newLibrary()

	require.NoError(t, l.moving().Rename(t.Context(), stable, nightly, models.Release{}))

	assert.Equal(t, nightly, l.linked)
	assert.Equal(t, map[domain.Namespace]domain.Namespace{nightly: stable}, l.rows)
}

func TestRename_ARowThatCannotBeWritten_GivesTheFolderBack(
	t *testing.T,
) {
	l := newLibrary()
	l.failing["row"] = assert.AnError

	require.ErrorIs(t, l.moving().Rename(t.Context(), stable, nightly, models.Release{}), assert.AnError)

	assert.Equal(t, stable, l.places["folder"])
	assert.Equal(t, map[domain.Namespace]domain.Namespace{stable: ""}, l.rows)
}

func TestFinishRenames_WhatWasFinishedMeanwhile_StaysAsItIs(
	t *testing.T,
) {
	l := newLibrary()
	l.moved, l.places["folder"] = map[domain.Namespace]domain.Namespace{nightly: stable}, nightly
	l.onHold = func() { l.rows = map[domain.Namespace]domain.Namespace{nightly: stable} }

	l.moving().FinishRenames(t.Context(), l.hold)

	assert.Equal(t, nightly, l.places["folder"])
}

func TestFinishRenames_TheOldArrowIsInstalledAgain_BelongsToThePerson(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateInstalling, domain.ArrowStateRunning} {
		l := newLibrary()
		l.rows[nightly] = stable
		l.states = map[domain.Namespace]domain.ArrowState{stable: state}

		l.moving().FinishRenames(t.Context(), l.hold)
		l.states = nil
		l.moving().FinishRenames(t.Context(), l.hold)

		assert.Equal(t, map[domain.Namespace]domain.Namespace{stable: "", nightly: ""}, l.rows, state)
		assert.Empty(t, l.calls)
	}
}
