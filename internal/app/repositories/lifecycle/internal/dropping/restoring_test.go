package dropping

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func updatedTo(
	ns domain.Namespace,
) domain.Arrow {
	replaced := *naming(ns)
	replaced.Namespace = app
	return replaced
}

func TestRestore_WhatTheUpdateBroughtMakesWayAgain(
	t *testing.T,
) {
	half, yielded, back, needed, offered := "yield "+newer.String(), "yield "+tools.String(), "regain "+library.String(), "needed "+library.String(), "regain "+tools.String()
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
		err    error
	}{
		{"all goes well", func(*shelf) {}, []string{yielded, half, back, needed, offered}, nil},
		{"what is needed isn't marked any more", func(now *shelf) {
			now.rows[library] = domain.Arrow{Namespace: library, InstalledAt: installedAt}
		}, []string{yielded, half, back, offered}, nil},
		{"its names can't be moved", func(now *shelf) { now.refused["regain"] = assert.AnError }, []string{yielded, half, back, offered}, assert.AnError},
		{"another one has its names", func(now *shelf) { now.refused["regain"] = wizard.ErrNameTaken }, []string{yielded, half, back, offered}, wizard.ErrNameTaken},
		{"what was brought can't make way", func(now *shelf) { now.refused["yield"] = assert.AnError }, []string{yielded, half, back, needed, offered}, assert.AnError},
		{"its mark can't be taken away", func(now *shelf) { now.refused["needed"] = assert.AnError }, []string{yielded, half, back, needed, offered}, assert.AnError},
		{"the library can't be read", func(now *shelf) { now.refused["list"] = assert.AnError }, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.rows[newer], now.rows[asked] = domain.Arrow{Namespace: newer}, domain.Arrow{Namespace: asked, InstalledAt: installedAt}
			now.name(newer, tools, domain.OSLinuxAMD64)
			now.name(tools, library, domain.OSLinuxAMD64)
			tc.change(now)

			err := now.dropping().Restore(t.Context(), updatedTo(newer), manifest.Fetched{Needs: []domain.Namespace{library}})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestRestore_TheMarkOfWhatWasNeverInstalledEnds(
	t *testing.T,
) {
	now := newShelf()
	now.rows[newer] = domain.Arrow{Namespace: newer, Dropped: true}

	require.NoError(t, now.dropping().Restore(t.Context(), updatedTo(newer), manifest.Fetched{}))

	assert.Equal(t, []string{"yield " + newer.String(), "needed " + newer.String()}, now.calls)
}

func TestRestore_WhatIsNeededComesBeforeWhatOnlyMadeWay(
	t *testing.T,
) {
	now := newShelf()
	now.rows[library] = domain.Arrow{Namespace: library, InstalledAt: installedAt, Dropped: true}
	now.rows[newer], now.states[newer] = domain.Arrow{Namespace: newer, InstalledAt: installedAt.Add(time.Hour)}, domain.ArrowStateReady
	now.rows[asked], now.states[asked] = domain.Arrow{Namespace: asked, InstalledAt: installedAt}, domain.ArrowStateReady
	installed := manifest.Fetched{Needs: []domain.Namespace{library}, Aside: []domain.Namespace{library, newer}}

	require.NoError(t, now.dropping().Restore(t.Context(), updatedTo(newer), installed))

	assert.Equal(t, []string{
		"yield " + newer.String(), "regain " + library.String(), "needed " + library.String(), "regain " + newer.String(),
	}, now.calls)
	assert.Equal(t, []domain.Namespace{app, app}, now.from)
}

func TestRestore_WhatBothVersionsNeedThroughAnotherKeepsItsNames(
	t *testing.T,
) {
	now := newShelf()
	now.rows[library] = domain.Arrow{Namespace: library, InstalledAt: installedAt}
	now.rows[newer] = domain.Arrow{Namespace: newer, InstalledAt: installedAt.Add(time.Hour), Dropped: true}
	now.name(tools, library, domain.OSLinuxAMD64)
	now.name(newer, library, domain.OSLinuxAMD64)

	require.NoError(t, now.dropping().Restore(t.Context(), updatedTo(newer), manifest.Fetched{Needs: []domain.Namespace{tools}}))

	assert.Equal(t, []string{
		"yield " + newer.String(), "regain " + tools.String(), "needed " + tools.String(),
	}, now.calls)
}
