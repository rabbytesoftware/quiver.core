package netbridge_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type hookedRouter struct {
	mocks.Router
	onAsk func(port int)
}

func (r *hookedRouter) Forward(
	ctx context.Context,
	port int,
	protocol domainNetbridge.Protocol,
	lease time.Duration,
) (time.Duration, error) {
	defer r.onAsk(port)
	return r.Router.Forward(ctx, port, protocol, lease)
}

func (r *hookedRouter) Reverse(
	ctx context.Context,
	port int,
	protocol domainNetbridge.Protocol,
) error {
	defer r.onAsk(port)
	return r.Router.Reverse(ctx, port, protocol)
}

func TestExpose_OpensExactlyWhatIsNamed(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))

	f.expose(t, game, "GAME_PORT")
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1])}, f.ports(t, game))

	f.expose(t, game, "ADMIN_PORT")
	assert.ElementsMatch(t, []string{asksClose(free[0]), asksOpen(free[1])}, f.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0]), open("ADMIN_PORT", free[1])}, f.ports(t, game))

	f.expose(t, game, "ADMIN_PORT")
	assert.Empty(t, f.router.Asked(), "asking twice changes nothing")

	f.expose(t, game)
	assert.Equal(t, []string{asksClose(free[1])}, f.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1])}, f.ports(t, game))
}

func TestExpose_LeavesOtherOwnersAlone(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.reserve(t, database, tcp("GAME_PORT", free[1]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	f.expose(t, database)

	assert.Empty(t, f.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestExpose_RouterRefuses_IsReservedAndAskedAgain(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.router.Refuse(errRouter)

	f.expose(t, game, "GAME_PORT")
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))

	f.router.Refuse(nil)
	f.expose(t, game, "GAME_PORT")
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
	assert.Equal(t, []string{asksOpen(free[0]), asksOpen(free[0])}, f.router.Asked())
}

func TestExpose_WhatWasNeverOpened_IsNotAskedBack(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.router.Refuse(errRouter)
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	f.expose(t, game)

	assert.Empty(t, f.router.Asked(), "the mapping on the router is someone else's")
	require.NoError(t, f.Release(context.Background(), game))
	f.reserve(t, database, chosen("DATABASE_PORT", free[0]))
}

func TestExpose_WhatTheRouterMayHaveOpened_IsAskedBack(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.router.Refuse(fmt.Errorf("%w: %w", strategies.ErrInDoubt, errRouter))
	f.expose(t, game, "GAME_PORT")
	f.router.Refuse(nil)
	f.router.Asked()

	f.expose(t, game)

	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())
}

func TestExpose_ForwardingOff_AsksNoRouter(
	t *testing.T,
) {
	events, snapshots, readModel := asynxstore.New(), asynxstore.NewSnapshots(), store.NewPortMemory()
	stores := func(b *netbridge.Builder) {
		b.WithEventStore(events).WithSnapshotStore(snapshots).WithStore(readModel)
	}
	free := freePorts(t, 1)
	before := newFixture(t, stores)
	before.reserve(t, game, tcp("GAME_PORT", free[0]))
	before.expose(t, game, "GAME_PORT")

	off := newFixture(t, stores, func(b *netbridge.Builder) { b.WithForwarding(false) })
	off.StartRenewal(context.Background())
	off.expose(t, game, "GAME_PORT")

	assert.True(t, before.Forwards())
	assert.False(t, off.Forwards())
	assert.Empty(t, off.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, off.ports(t, game))
}

func TestExpose_ARouterThatOnlyOpensForGood_IsExplainedOnce(
	t *testing.T,
) {
	logged := captureLog(t)
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.router.Refuse(strategies.ErrOnlyPermanent)

	f.expose(t, game, "GAME_PORT", "ADMIN_PORT")
	f.expose(t, game, "GAME_PORT", "ADMIN_PORT")

	assert.Equal(t, 1, strings.Count(logged.String(), "\n"), logged.String())
	assert.Contains(t, logged.String(), strategies.ErrOnlyPermanent.Error())
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1])}, f.ports(t, game))
}

func TestRenewal(
	t *testing.T,
) {
	t.Run("asks at half of what was granted", inBubble(renewsAtHalfOfWhatWasGranted))
	t.Run("a refused one closes the port only when its lease is over", inBubble(refusedUntilTheLeaseIsOver))
	t.Run("a port that was closed meanwhile stays closed", inBubble(leavesClosedPortsClosed))
	t.Run("tries a refused closing again and never renews it", inBubble(closesWhatTheRouterRefusedToClose))
	t.Run("a port that can't be closed is gone with its lease", inBubble(endsWithItsLease))
	t.Run("says once a lease that a port can't be closed", inBubble(warnsOnceThatAPortIsNotClosed))
}

func renewsAtHalfOfWhatWasGranted(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.router.Grant(20 * time.Minute)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	synctest.Wait()
	f.router.Asked()

	f.tickAfter(9 * time.Minute)
	assert.Empty(t, f.router.Asked())

	f.tickAfter(time.Minute)
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())

	f.tickAfter(9 * time.Minute)
	assert.Empty(t, f.router.Asked())
}

func refusedUntilTheLeaseIsOver(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	f.router.Refuse(errRouter)

	f.tickAfter(30 * time.Minute)
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))

	f.tickAfter(30 * time.Minute)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))

	f.router.Refuse(nil)
	f.tickAfter(30 * time.Minute)
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
}

func leavesClosedPortsClosed(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	f.expose(t, game)
	f.router.Asked()

	f.tickAfter(time.Hour)

	assert.Empty(t, f.router.Asked())
}

func closesWhatTheRouterRefusedToClose(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	synctest.Wait()
	f.router.Refuse(errRouter)
	f.expose(t, game)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
	f.router.Refuse(nil)
	f.router.Asked()

	f.tickAfter(30 * time.Second)
	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())

	f.tickAfter(30 * time.Minute)
	assert.Empty(t, f.router.Asked())
}

func warnsOnceThatAPortIsNotClosed(
	t *testing.T,
) {
	logged := captureLog(t)
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	synctest.Wait()
	f.router.Refuse(errRouter)
	f.expose(t, game)
	f.router.Asked()

	for range 5 {
		f.tickAfter(30 * time.Second)
	}

	closes := asksClose(free[0])
	assert.Equal(t, []string{closes, closes, closes, closes, closes}, f.router.Asked())
	assert.Equal(t, 1, strings.Count(logged.String(), "port not closed yet"), logged.String())
}

func endsWithItsLease(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	synctest.Wait()
	f.router.Refuse(errRouter)
	f.expose(t, game)
	f.router.Asked()

	f.tickAfter(30 * time.Minute)
	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())

	f.tickAfter(30 * time.Minute)
	f.tickAfter(30 * time.Minute)
	assert.Empty(t, f.router.Asked())
}

func TestStart_ClosesWhatTheCoreBeforeLeftOpen(
	t *testing.T,
) {
	dir, free := t.TempDir(), freePorts(t, 2)
	before := newFixture(t, onDisk(t, dir))
	before.reserve(t, game, tcp("GAME_PORT", free[0]))
	before.reserve(t, database, tcp("DATABASE_PORT", free[1]))
	before.expose(t, game, "GAME_PORT")
	before.expose(t, database, "DATABASE_PORT")
	require.NoError(t, before.Shutdown(context.Background()))
	before.router.Asked()

	after := newFixture(t, onDisk(t, dir))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, after.ports(t, game))
	after.expose(t, game, "GAME_PORT")
	after.StartRenewal(context.Background())
	after.ticks <- *after.now
	require.NoError(t, after.StopRenewal(context.Background()))

	assert.Empty(t, before.router.Asked(), "Shutdown leaves the router as it is")
	assert.Equal(t, []string{asksOpen(free[0]), asksClose(free[1])}, after.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, after.ports(t, game))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("DATABASE_PORT", free[1])}, after.ports(t, database))
}

func TestARouterThatDoesNotAnswer(
	t *testing.T,
) {
	t.Run("keeps no other arrow waiting", inBubble(keepsNoOtherArrowWaiting))
	t.Run("is asked to close every port of an arrow at once", inBubble(asksToCloseEveryPortAtOnce))
	t.Run("is asked to open one port of an arrow after another", inBubble(asksToOpenOnePortAfterAnother))
	t.Run("a close waits for the open before it", inBubble(closesAfterTheOpenBeforeIt))
	t.Run("leaves time for the ports to be written", inBubble(endsInParts))
}

func silentFor(
	t *testing.T,
	silent int,
) (f fixture, router *hookedRouter, answer func()) {
	t.Helper()
	answered := make(chan struct{})
	router = &hookedRouter{onAsk: func(port int) {
		if port == silent {
			<-answered
		}
	}}
	return newFixture(t, through(router)), router, func() { close(answered) }
}

func (f fixture) exposeInTheBackground(
	ctx context.Context,
	owner string,
	names ...string,
) <-chan error {
	exposed := make(chan error, 1)
	go func() { exposed <- f.Expose(ctx, owner, names) }()
	synctest.Wait()
	return exposed
}

func keepsNoOtherArrowWaiting(
	t *testing.T,
) {
	free := freePorts(t, 3)
	f, router, answer := silentFor(t, free[0])
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.reserve(t, database, tcp("DATABASE_PORT", free[1]))
	f.expose(t, database, "DATABASE_PORT")
	exposed := f.exposeInTheBackground(context.Background(), game, "GAME_PORT")
	router.Asked()

	f.expose(t, database)
	f.reserve(t, nightly, chosen("GAME_PORT", free[2]))
	require.NoError(t, f.Reassign(context.Background(), nightly, "github.com/acme/game@beta"))
	require.NoError(t, f.Release(context.Background(), game))

	assert.Equal(t, []string{asksClose(free[1])}, router.Asked())
	answer()
	require.NoError(t, <-exposed)
	synctest.Wait()
	assert.Equal(t, []string{asksClose(free[0])}, router.Asked())
}

func asksToCloseEveryPortAtOnce(
	t *testing.T,
) {
	free, answered := freePorts(t, 3), make(chan struct{})
	router := &hookedRouter{onAsk: func(int) {}}
	f := newFixture(t, through(router))
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]), tcp("BACKUP_PORT", free[2]))
	f.expose(t, game, "GAME_PORT", "ADMIN_PORT", "BACKUP_PORT")
	router.Asked()
	router.onAsk = func(int) { <-answered }

	closed := f.exposeInTheBackground(context.Background(), game)

	assert.ElementsMatch(t, []string{asksClose(free[0]), asksClose(free[1]), asksClose(free[2])}, router.Asked())
	close(answered)
	require.NoError(t, <-closed)
	assert.ElementsMatch(t, []domainNetbridge.ReservedPort{
		reserved("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1]), reserved("BACKUP_PORT", free[2]),
	}, f.ports(t, game))
}

type crampedRouter struct {
	mocks.Router
	busy   sync.Mutex
	answer chan struct{}
}

func (r *crampedRouter) Forward(
	ctx context.Context,
	port int,
	protocol domainNetbridge.Protocol,
	lease time.Duration,
) (time.Duration, error) {
	if !r.busy.TryLock() {
		return 0, errRouter
	}
	defer r.busy.Unlock()
	<-r.answer
	return r.Router.Forward(ctx, port, protocol, lease)
}

func asksToOpenOnePortAfterAnother(
	t *testing.T,
) {
	free, cramped := freePorts(t, 3), &crampedRouter{answer: make(chan struct{})}
	f := newFixture(t, through(cramped))
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]), tcp("BACKUP_PORT", free[2]))

	opened := f.exposeInTheBackground(context.Background(), game, "GAME_PORT", "ADMIN_PORT", "BACKUP_PORT")
	close(cramped.answer)

	require.NoError(t, <-opened)
	assert.ElementsMatch(t, []domainNetbridge.ReservedPort{
		open("GAME_PORT", free[0]), open("ADMIN_PORT", free[1]), open("BACKUP_PORT", free[2]),
	}, f.ports(t, game))
}

func closesAfterTheOpenBeforeIt(
	t *testing.T,
) {
	free := freePorts(t, 1)
	f, router, answer := silentFor(t, free[0])
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	opening, giveUp := context.WithCancel(context.Background())
	opened := f.exposeInTheBackground(opening, game, "GAME_PORT")
	giveUp()
	require.ErrorIs(t, <-opened, context.Canceled)

	closed := f.exposeInTheBackground(context.Background(), game)
	assert.Equal(t, []string{asksOpen(free[0])}, router.Asked())
	answer()

	require.NoError(t, <-closed)
	assert.Equal(t, []string{asksClose(free[0])}, router.Asked())
}

func endsInParts(
	t *testing.T,
) {
	free := freePorts(t, 1)
	f, _, answer := silentFor(t, free[0])
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	exposing, giveUp := context.WithCancel(context.Background())
	exposed := f.exposeInTheBackground(exposing, game, "GAME_PORT")
	giveUp()
	require.ErrorIs(t, <-exposed, context.Canceled)
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	began := time.Now()

	require.ErrorIs(t, f.Shutdown(ctx), context.DeadlineExceeded)

	assert.Equal(t, 4*time.Second, time.Since(began), "a quarter of the time, for the answer that never came")
	answer()
}

func TestExpose_WantedAgainWhileItIsClosed(
	t *testing.T,
) {
	t.Run("is opened again", inBubble(opensAgainAfterClosing))
}

func opensAgainAfterClosing(
	t *testing.T,
) {
	free := freePorts(t, 1)
	router := &hookedRouter{onAsk: func(int) {}}
	f := newFixture(t, through(router))
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	router.Asked()
	var reopened <-chan error
	router.onAsk = func(int) {
		router.onAsk = func(int) {}
		reopened = f.exposeInTheBackground(context.Background(), game, "GAME_PORT")
	}

	f.expose(t, game)
	require.NoError(t, <-reopened)

	assert.Equal(t, []string{asksClose(free[0]), asksOpen(free[0])}, router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestExpose_InterruptedWhileClosing_RecordsNothing(
	t *testing.T,
) {
	events, snapshots, readModel, free := asynxstore.New(), asynxstore.NewSnapshots(), store.NewPortMemory(), freePorts(t, 1)
	router := &hookedRouter{onAsk: func(int) {}}
	f := newFixture(t, through(router), over(events, snapshots), func(b *netbridge.Builder) { b.WithStore(readModel) })
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	closing, interrupt := context.WithCancel(context.Background())
	router.onAsk = func(int) { interrupt() }

	require.ErrorIs(t, f.Expose(closing, game, nil), context.Canceled)
	require.NoError(t, f.Shutdown(context.Background()))

	row, err := readModel.FindByPort(context.Background(), free[0])
	require.NoError(t, err)
	assert.Equal(t, &ports.PortAllocation{Port: free[0], Protocol: domainNetbridge.ProtocolTCP, OwnerKey: game, Name: "GAME_PORT", Open: true}, row)
}

func TestExpose_InterruptedWhileClosing_StaysRecordedAsOpen(
	t *testing.T,
) {
	dir, free := t.TempDir(), freePorts(t, 1)
	closing, interrupt := context.WithCancel(context.Background())
	router := &hookedRouter{onAsk: func(int) {}}
	before := newFixture(t, onDisk(t, dir), through(router))
	before.reserve(t, game, tcp("GAME_PORT", free[0]))
	before.expose(t, game, "GAME_PORT")
	router.onAsk = func(int) { interrupt() }

	require.ErrorIs(t, before.Expose(closing, game, nil), context.Canceled)
	require.NoError(t, before.Shutdown(context.Background()))

	assert.Equal(t, []string{asksOpen(free[0]), asksClose(free[0])}, router.Asked())
	after := newFixture(t, onDisk(t, dir))
	after.expose(t, game)
	assert.Equal(t, []string{asksClose(free[0])}, after.router.Asked(), "it is closed again at the next start")
}

func TestRenewal_InterruptedInARound_AsksNothingMore(
	t *testing.T,
) {
	free := freePorts(t, 2)
	renewing, interrupt := context.WithCancel(context.Background())
	router := &hookedRouter{onAsk: func(int) {}}
	f := newFixture(t, through(router))
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "GAME_PORT", "ADMIN_PORT")
	router.Asked()
	router.onAsk = func(int) { interrupt() }
	*f.now = f.now.Add(30 * time.Minute)

	f.StartRenewal(renewing)
	<-renewing.Done()
	require.NoError(t, f.StopRenewal(context.Background()))
	require.NoError(t, f.Shutdown(context.Background()))

	assert.Len(t, router.Asked(), 1)
}
