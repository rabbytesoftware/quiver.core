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

			_, holder, busy := turns.TakeToUninstall(server)
			leave()
			done, _, free := turns.TakeToUninstall(server)
			_, itself, twice := turns.TakeToUninstall(server)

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

	_, waited := turns.AwaitToUninstall(gone, server, atOnce)
	go func() {
		done, err := turns.AwaitToUninstall(t.Context(), server, atOnce)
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
		name   string
		job    domain.Namespace
		parent domain.Namespace
		busy   bool
	}{
		{"its extension", maps, server, true},
		{"itself", server, server, true},
		{"an extension of another version", themes, server, false},
		{"another version", olderServer, server, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			first, second := turnsOf(), turnsOf()
			job := jobOf(tc.job, downloadjob.VerbUpdate)
			_, _, err := first.Enter(t.Context(), job)
			require.NoError(t, err)
			_, _, err = second.TakeToUninstall(tc.parent)
			require.NoError(t, err)

			_, _, refused := first.TakeToUninstall(tc.parent)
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
			done, _ := turns.AwaitToUninstall(t.Context(), server, atOnce)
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

func atOnce(
	context.Context,
) error {
	return nil
}

func installingMaps(
	t *testing.T,
	turns *parentturn.ParentTurn,
) (leave func()) {
	t.Helper()
	leave, entered, err := turns.Enter(t.Context(), jobOf(maps, downloadjob.VerbInstall))
	require.NoError(t, err)
	require.True(t, entered)
	return leave
}

func TestAwaitToUninstall_AnotherUninstallIsRefusedWhileOneWaits(
	t *testing.T,
) {
	turns := turnsOf()
	defer installingMaps(t, turns)()
	busy := apperrors.NewFamilyBusy("uninstall", server, domain.ArrowStateUninstalling)

	_, err := turns.AwaitToUninstall(t.Context(), server, func(ctx context.Context) error {
		_, _, taken := turns.TakeToUninstall(server)
		_, awaited := turns.AwaitToUninstall(ctx, server, atOnce)
		assert.Equal(t, []error{busy, busy}, []error{taken, awaited})
		assert.True(t, turns.IsLeaving(server))
		return assert.AnError
	})

	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, turns.IsLeaving(server))
}

func TestAwaitToUninstall_HasItsPlaceBeforeItPrepares(
	t *testing.T,
) {
	turns := turnsOf()
	leave := installingMaps(t, turns)

	done, err := turns.AwaitToUninstall(t.Context(), server, func(ctx context.Context) error {
		leave()
		free, err := turns.IsFree(ctx, jobOf(skins, downloadjob.VerbInstall))
		assert.False(t, free)
		return err
	})

	require.NoError(t, err)
	done()
}

func TestJoin_TheJobBelongsToItsNewParent(
	t *testing.T,
) {
	turns, linked := turnsOf(), []domain.Namespace{}
	defer installingMaps(t, turns)()
	link := func() error {
		linked = append(linked, olderServer)
		return nil
	}

	require.NoError(t, turns.Join(t.Context(), maps, olderServer, link))

	assert.Equal(t, []domain.Namespace{olderServer}, linked)
	_, holder, busy := turns.TakeToUninstall(olderServer)
	assert.Equal(t, maps, holder)
	require.ErrorIs(t, busy, apperrors.ErrStateViolation)
	_, _, err := turns.TakeToUninstall(server)
	require.NoError(t, err)
}

func TestJoin_AnUninstallOfTheFormerParentGoesOn(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		turns, taken := turnsOf(), make(chan func(), 1)
		defer installingMaps(t, turns)()
		go func() {
			done, _ := turns.AwaitToUninstall(t.Context(), server, atOnce)
			taken <- done
		}()
		synctest.Wait()
		require.Empty(t, taken)

		require.NoError(t, turns.Join(t.Context(), maps, olderServer, func() error { return nil }))

		(<-taken)()
	})
}

func TestJoin_AParentThatLeaves(
	t *testing.T,
) {
	turns := turnsOf()
	leave := installingMaps(t, turns)
	defer leave()
	done, _, err := turns.TakeToUninstall(olderServer)
	require.NoError(t, err)
	neverLinked := func() error { return assert.AnError }

	refused := turns.Join(t.Context(), maps, olderServer, neverLinked)
	unwritten := turns.Return(t.Context(), maps, olderServer, neverLinked)
	done()
	afterwards := turns.Join(t.Context(), maps, olderServer, func() error { return nil })

	assert.Equal(t, apperrors.NewFamilyBusy("install", olderServer, domain.ArrowStateUninstalling), refused)
	require.ErrorIs(t, unwritten, assert.AnError)
	require.NoError(t, afterwards)
}

func TestTakeToUninstall_NamesWhoIsBusyWhileThatOneMoves(
	t *testing.T,
) {
	const often = 200
	turns, refused := turnsOf(), make(chan error, often)
	defer installingMaps(t, turns)()

	go func() {
		for range often {
			_, _, busy := turns.TakeToUninstall(server)
			refused <- busy
		}
	}()
	for range often {
		require.NoError(t, turns.Join(t.Context(), maps, server, func() error { return nil }))
	}

	for range often {
		assert.Equal(t, apperrors.NewFamilyBusy("uninstall", maps, domain.ArrowStateInstalling), <-refused)
	}
}

func TestWithdrawFrom_AnExtensionStaysWhereItIsUntilItsJobIsCancelled(
	t *testing.T,
) {
	turns, happened, answer := turnsOf(), make(chan string, 2), make(chan error, 1)
	link := func() error {
		happened <- "moved"
		return nil
	}
	impatient, giveUp := context.WithCancel(t.Context())
	giveUp()
	var joined, returned error
	cancel := func(ctx context.Context) error {
		joined = turns.Join(impatient, maps, olderServer, link)
		returned = turns.Return(impatient, maps, olderServer, link)
		go func() { answer <- turns.Join(ctx, maps, olderServer, link) }()
		happened <- "cancelled"
		return nil
	}

	require.NoError(t, turns.WithdrawFrom(t.Context(), server, maps, cancel))

	require.NoError(t, <-answer)
	require.ErrorIs(t, joined, context.Canceled)
	require.ErrorIs(t, returned, context.Canceled)
	assert.Equal(t, []string{"cancelled", "moved"}, []string{<-happened, <-happened})
}

type withdrawal struct {
	name      string
	extension domain.Namespace
	refused   error
	want      int
	wantErr   error
}

func TestWithdrawFrom_WhoseJobIsCancelled(
	t *testing.T,
) {
	testCases := []withdrawal{
		{"an extension of the parent", maps, nil, 1, nil},
		{"a job that can't be cancelled", maps, assert.AnError, 1, assert.AnError},
		{"an extension of another version", themes, nil, 0, nil},
		{"an extension that isn't linked", olderServer, nil, 0, nil},
		{"an extension whose link cannot be read", unread, nil, 0, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkWithdrawal(t, tc) })
	}
}

func checkWithdrawal(
	t *testing.T,
	tc withdrawal,
) {
	t.Helper()
	turns, cancelled := turnsOf(), 0
	cancel := func(context.Context) error {
		cancelled++
		return tc.refused
	}

	err := turns.WithdrawFrom(t.Context(), server, tc.extension, cancel)

	require.ErrorIs(t, err, tc.wantErr)
	assert.Equal(t, tc.want, cancelled)
	assert.NoError(t, turns.Join(t.Context(), tc.extension, olderServer, func() error { return nil }))
}

func TestOnChange_AnUninstallThatIsOnlyTriedChangesNothing(
	t *testing.T,
) {
	calls := []string{}
	turns := turnsOf()
	turns.OnFree(func() { calls = append(calls, "free") })
	turns.OnChange(func() { calls = append(calls, "changed") })
	tried, _, err := turns.TakeToUninstall(server)
	require.NoError(t, err)
	tried()
	require.Equal(t, []string{"free"}, calls)

	done, _, err := turns.Enter(t.Context(), jobOf(server, downloadjob.VerbUpdate))
	require.NoError(t, err)
	done()

	assert.Equal(t, []string{"free", "changed", "free"}, calls)
}

func TestEnter_UpdatesThatDropTheSameGoOneAfterTheOther(
	t *testing.T,
) {
	const library, gadget = domain.Namespace("github.com/acme/library@stable"), domain.Namespace("github.com/acme/gadget@stable")
	first, second, other := domain.Namespace("github.com/acme/first@stable"), domain.Namespace("github.com/acme/second@stable"), domain.Namespace("github.com/acme/other@stable")
	drops := map[domain.Namespace][]domain.Namespace{first: {library}, second: {gadget, library}, other: {gadget}}
	turns, freed := turnsOf(), 0
	turns.OnFree(func() { freed++ })
	turns.DroppedBy(func(
		_ context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error) {
		return drops[job.Namespace], nil
	})
	entering := func(ns domain.Namespace) (func(), bool) {
		done, entered, err := turns.Enter(t.Context(), jobOf(ns, downloadjob.VerbUpdate))
		require.NoError(t, err)
		isFree, err := turns.IsFree(t.Context(), jobOf(ns, downloadjob.VerbUpdate))
		require.NoError(t, err)
		assert.Equal(t, entered, isFree)
		return done, entered
	}

	doneFirst, entered := entering(first)
	require.True(t, entered)
	_, entered = entering(second)
	require.False(t, entered)
	doneOther, entered := entering(other)
	require.True(t, entered)
	doneFirst()
	_, entered = entering(second)
	require.False(t, entered)
	doneOther()
	require.Equal(t, 2, freed)
	_, entered = entering(second)

	assert.True(t, entered)
}

func TestEnter_WhatAnUpdateDropsCannotBeRead(
	t *testing.T,
) {
	turns := turnsOf()
	turns.DroppedBy(func(
		context.Context,
		downloadjob.Job,
	) ([]domain.Namespace, error) {
		return nil, assert.AnError
	})

	_, _, err := turns.Enter(t.Context(), jobOf(server, downloadjob.VerbUpdate))
	require.ErrorIs(t, err, assert.AnError)
	_, err = turns.IsFree(t.Context(), jobOf(server, downloadjob.VerbUpdate))

	require.ErrorIs(t, err, assert.AnError)
}
