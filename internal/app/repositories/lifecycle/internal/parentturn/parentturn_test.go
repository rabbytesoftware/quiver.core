package parentturn_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	maps        = domain.Namespace("github.com/acme/maps@stable")
	skins       = domain.Namespace("github.com/acme/skins@stable")
	server      = domain.Namespace("github.com/acme/server@stable")
	themes      = domain.Namespace("github.com/acme/themes@stable")
	unread      = domain.Namespace("github.com/acme/unread@stable")
	olderServer = domain.Namespace("github.com/acme/server@v1.*")
)

type rows map[domain.Namespace]*domain.Arrow

func (r rows) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row, found := r[ns]
	if !found {
		return nil, apperrors.ErrNotFound
	}
	if row == nil {
		return nil, assert.AnError
	}
	return row, nil
}

type links map[domain.Namespace]domain.Namespace

func (l links) ParentOf(
	_ context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	parent, linked = l[extension]
	if extension == unread {
		return "", false, assert.AnError
	}
	return parent, linked, nil
}

func turnsOf() *parentturn.ParentTurn {
	return parentturn.New(family(), links{maps: server, skins: server, themes: olderServer})
}

func family() rows {
	extending := &domain.Arrow{Extends: &domain.Extends{Arrow: server.BareNamespace()}}
	return rows{maps: extending, skins: extending, themes: extending, unread: extending, server: {}, olderServer: {}}
}

func jobOf(
	ns domain.Namespace,
	verb downloadjob.Verb,
) downloadjob.Job {
	return downloadjob.Job{ID: string(verb) + " " + ns.String(), Namespace: ns, Verb: verb}
}

func TestEnter_WhoWaitsWhileAnExtensionIsInstalled(
	t *testing.T,
) {
	installing := jobOf(maps, downloadjob.VerbInstall)
	testCases := []struct {
		name string
		job  downloadjob.Job
		free bool
	}{
		{"another extension", jobOf(skins, downloadjob.VerbInstall), false},
		{"an update of another extension", jobOf(skins, downloadjob.VerbUpdate), false},
		{"an update of the parent", jobOf(server, downloadjob.VerbUpdate), false},
		{"an update of another version of the parent", jobOf(olderServer, downloadjob.VerbUpdate), false},
		{"an install of the parent", jobOf(server, downloadjob.VerbInstall), true},
		{"an update of an arrow without a row", jobOf("github.com/acme/other@stable", downloadjob.VerbUpdate), true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			turns := turnsOf()
			leave, entered, err := turns.Enter(t.Context(), installing)
			require.NoError(t, err)
			require.True(t, entered)

			free, err := turns.IsFree(t.Context(), tc.job)
			require.NoError(t, err)
			_, otherEntered, err := turns.Enter(t.Context(), tc.job)
			require.NoError(t, err)
			itself, err := turns.IsFree(t.Context(), installing)
			require.NoError(t, err)
			leave()
			afterwards, err := turns.IsFree(t.Context(), tc.job)
			require.NoError(t, err)

			assert.True(t, afterwards)
			assert.Equal(t, []bool{tc.free, tc.free, true}, []bool{free, otherEntered, itself})
		})
	}
}

func TestEnter_ARowThatCannotBeRead(
	t *testing.T,
) {
	turns := parentturn.New(rows{maps: nil}, links{})

	_, entered, err := turns.Enter(t.Context(), jobOf(maps, downloadjob.VerbInstall))
	_, notRead := turns.IsFree(t.Context(), jobOf(maps, downloadjob.VerbInstall))

	require.ErrorIs(t, err, assert.AnError)
	require.ErrorIs(t, notRead, assert.AnError)
	assert.False(t, entered)
}

func TestTakeToUninstall_NamesWhoIsBusy(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		job   downloadjob.Job
		doing domain.ArrowState
	}{
		{"an extension that is installed", jobOf(maps, downloadjob.VerbInstall), domain.ArrowStateInstalling},
		{"an extension that is updated", jobOf(maps, downloadjob.VerbUpdate), domain.ArrowStateUpdating},
		{"its own update", jobOf(server, downloadjob.VerbUpdate), domain.ArrowStateUpdating},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			turns := turnsOf()
			leave, _, err := turns.Enter(t.Context(), tc.job)
			require.NoError(t, err)

			_, holder, busy := turns.TakeToUninstall(server, []domain.Namespace{maps, skins})
			leave()
			done, _, free := turns.TakeToUninstall(server, []domain.Namespace{maps, skins})
			_, itself, twice := turns.TakeToUninstall(server, []domain.Namespace{maps, skins})

			assert.Equal(t, tc.job.Namespace, holder)
			assert.Equal(t, apperrors.NewFamilyBusy("uninstall", tc.job.Namespace, tc.doing), busy)
			require.NoError(t, free)
			assert.Equal(t, server, itself)
			assert.Equal(t, apperrors.NewFamilyBusy("uninstall", server, domain.ArrowStateUninstalling), twice)
			done()
		})
	}
}

func TestAwaitToUninstall(
	t *testing.T,
) {
	turns, freed := turnsOf(), make(chan struct{}, 10)
	turns.OnFree(func() { freed <- struct{}{} })
	leave, _, err := turns.Enter(t.Context(), jobOf(maps, downloadjob.VerbInstall))
	require.NoError(t, err)
	gone, giveUp := context.WithCancel(t.Context())
	giveUp()
	taken := make(chan func(), 1)

	_, waited := turns.AwaitToUninstall(gone, server, nil)
	go func() {
		done, err := turns.AwaitToUninstall(t.Context(), server, nil)
		assert.NoError(t, err)
		taken <- done
	}()
	assert.Empty(t, taken)
	leave()

	require.ErrorIs(t, waited, context.Canceled)
	<-freed
	(<-taken)()
	free, err := turns.IsFree(t.Context(), jobOf(maps, downloadjob.VerbInstall))
	require.NoError(t, err)
	assert.True(t, free)
}

func TestTakeToUninstall_OnlyWhatBelongsToTheVersionHoldsItUp(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		job        domain.Namespace
		parent     domain.Namespace
		extensions []domain.Namespace
		busy       bool
	}{
		{"its extension", maps, server, []domain.Namespace{maps}, true},
		{"one that has just joined it", themes, server, []domain.Namespace{themes}, true},
		{"itself", server, server, nil, true},
		{"an extension of another version", themes, server, []domain.Namespace{maps}, false},
		{"an extension of another version, and it has none", themes, server, nil, false},
		{"another version", olderServer, server, []domain.Namespace{maps}, false},
		{"another version, and it has none", olderServer, server, nil, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			first, second := turnsOf(), turnsOf()
			job := jobOf(tc.job, downloadjob.VerbUpdate)
			_, _, err := first.Enter(t.Context(), job)
			require.NoError(t, err)
			_, _, err = second.TakeToUninstall(tc.parent, tc.extensions)
			require.NoError(t, err)

			_, _, refused := first.TakeToUninstall(tc.parent, tc.extensions)
			_, entered, err := second.Enter(t.Context(), job)

			require.NoError(t, err)
			assert.Equal(t, tc.busy, refused != nil)
			assert.Equal(t, tc.busy, !entered)
		})
	}
}

func TestAwaitToUninstall_GoesBeforeTheJobsOfItsFamily(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		turns, taken := turnsOf(), make(chan func(), 1)
		leave, _, err := turns.Enter(t.Context(), jobOf(maps, downloadjob.VerbInstall))
		require.NoError(t, err)
		go func() {
			done, _ := turns.AwaitToUninstall(t.Context(), server, []domain.Namespace{maps, skins})
			taken <- done
		}()
		synctest.Wait()

		leave()
		_, entered, err := turns.Enter(t.Context(), jobOf(skins, downloadjob.VerbUpdate))
		require.NoError(t, err)

		assert.False(t, entered)
		(<-taken)()
		_, entered, err = turns.Enter(t.Context(), jobOf(skins, downloadjob.VerbUpdate))
		require.NoError(t, err)
		assert.True(t, entered)
	})
}

func TestEnter_ALinkThatCannotBeRead(
	t *testing.T,
) {
	_, entered, err := turnsOf().Enter(t.Context(), jobOf(unread, downloadjob.VerbInstall))

	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, entered)
}
