package removal

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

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
		{"another version of the parent", olderServer, apperrors.ErrDownloadAlreadyInstalling, []domain.Namespace{maps}, nil, []string{uninstallMaps, "leave"}},
		{"another version of an arrow without extensions", olderServer, apperrors.ErrDownloadAlreadyInstalling, nil, nil, []string{"leave"}},
		{"an extension of another version", skins, nil, []domain.Namespace{maps}, nil, []string{uninstallMaps, "leave"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked = tc.linked
			family.errors["may wait "+tc.busy.String()] = tc.installing
			turns := parentturn.New(family, family)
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
			turns := parentturn.New(family, family)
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

func TestRemoveWithParent_AllAreAskedBeforeAJobIsCancelled(
	t *testing.T,
) {
	family := newFamily()
	family.errors["may wait "+skins.String()] = apperrors.ErrDownloadAlreadyInstalling

	require.ErrorIs(t, family.remove(t.Context(), family.removal()), apperrors.ErrDownloadAlreadyInstalling)

	assert.Empty(t, family.withdrawn)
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

func TestRemoveWithParent_AJobThatIsQueuedMeanwhileWaits(
	t *testing.T,
) {
	family := newFamily()
	turns := parentturn.New(family, family)
	leave, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: maps, Verb: downloadjob.VerbUpdate})
	require.NoError(t, err)
	var isFree bool
	family.waiting = map[domain.Namespace]func(){maps: func() {
		leave()
		isFree, err = turns.IsFree(t.Context(), downloadjob.Job{ID: "i", Namespace: skins, Verb: downloadjob.VerbInstall})
	}}

	require.NoError(t, family.remove(t.Context(), family.removalInTurn(turns)))

	require.NoError(t, err)
	assert.False(t, isFree)
	assert.Contains(t, family.recorded(), "leave")
}

type movingAway struct {
	*family
	turns *parentturn.ParentTurn
	at    int
	asked int
	moved error
}

func (m *movingAway) asking(
	ns domain.Namespace,
) {
	if ns != maps {
		return
	}
	m.asked++
	if m.asked != m.at {
		return
	}
	m.moved = m.turns.Join(context.Background(), maps, "github.com/acme/server@v1.*", func() error {
		m.linked = []domain.Namespace{skins}
		return nil
	})
}

func TestRemoveWithParent_AnExtensionThatMovesAwayMeanwhileKeepsItsJob(
	t *testing.T,
) {
	for name, at := range map[string]int{"before the uninstall has its place": 1, "after the family was read": 2} {
		t.Run(name, func(t *testing.T) { checkMovedAway(t, at) })
	}
}

func checkMovedAway(
	t *testing.T,
	at int,
) {
	t.Helper()
	family := newFamily()
	family.linked = []domain.Namespace{maps, skins}
	turns := parentturn.New(family, family)
	leave, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "i", Namespace: maps, Verb: downloadjob.VerbInstall})
	require.NoError(t, err)
	defer leave()
	moving := &movingAway{family: family, turns: turns, at: at}
	family.asking = moving.asking

	require.NoError(t, family.remove(t.Context(), family.removalInTurn(turns)))

	require.NoError(t, moving.moved)
	assert.NotContains(t, family.withdrawn, maps)
	assert.Contains(t, family.withdrawn, skins)
	assert.Equal(t, "leave", family.recorded()[len(family.recorded())-1])
}

func TestRemoveWithParent_AnExtensionCannotMoveAwayWhileItsJobIsCancelled(
	t *testing.T,
) {
	for name, busy := range map[string]domain.Namespace{"the family is busy": maps, "the family is free": app} {
		t.Run(name, func(t *testing.T) { checkHeldStill(t, busy) })
	}
}

func checkHeldStill(
	t *testing.T,
	busy domain.Namespace,
) {
	t.Helper()
	family := newFamily()
	turns := parentturn.New(family, family)
	leave, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "i", Namespace: busy, Verb: downloadjob.VerbInstall})
	require.NoError(t, err)
	impatient, giveUp := context.WithCancel(t.Context())
	giveUp()
	moved := []error{}
	neverLinked := func() error { return assert.AnError }
	family.waiting = map[domain.Namespace]func(){maps: func() {
		moved = append(moved, turns.Join(impatient, maps, "github.com/acme/server@v1.*", neverLinked))
		leave()
	}}

	require.NoError(t, family.remove(t.Context(), family.removalInTurn(turns)))

	require.Len(t, moved, 1)
	require.ErrorIs(t, moved[0], context.Canceled)
	assert.Contains(t, family.withdrawn, maps)
}
