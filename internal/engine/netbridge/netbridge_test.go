package netbridge_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/char2cs/asynx/models"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

const (
	game     = "github.com/acme/game@stable"
	nightly  = "github.com/acme/game@nightly"
	database = "github.com/acme/database@stable"
)

var errRouter = errors.New("the router said no")

type fixture struct {
	netbridge.Netbridge
	router *mocks.Router
	ticks  chan time.Time
	now    *time.Time
}

func newFixture(
	t *testing.T,
	configure ...func(b *netbridge.Builder),
) fixture {
	t.Helper()
	now := time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC)
	f := fixture{router: &mocks.Router{}, ticks: make(chan time.Time), now: &now}
	builder := netbridge.New().
		WithEventStore(asynxstore.New()).
		WithSnapshotStore(asynxstore.NewSnapshots()).
		WithStrategies([]strategies.Strategy{f.router}).
		WithForwarding(true).
		WithLease(time.Hour).
		WithRenewalTicks(f.ticks).
		WithClock(func() time.Time { return now })
	for _, change := range configure {
		change(builder)
	}
	built, err := builder.Build(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() { _ = built.Shutdown(context.Background()) })
	f.Netbridge = built
	return f
}

func over(
	events models.Store,
	snapshots models.SnapshotStore,
) func(b *netbridge.Builder) {
	return func(b *netbridge.Builder) {
		b.WithEventStore(events).WithSnapshotStore(snapshots)
	}
}

func tcp(
	name string,
	preferred int,
) domainNetbridge.PortRequest {
	return domainNetbridge.PortRequest{Name: name, Protocol: domainNetbridge.ProtocolTCP, Preferred: preferred}
}

func reserved(
	name string,
	number int,
) domainNetbridge.ReservedPort {
	return domainNetbridge.ReservedPort{Name: name, Protocol: domainNetbridge.ProtocolTCP, Number: number}
}

func open(
	name string,
	number int,
) domainNetbridge.ReservedPort {
	port := reserved(name, number)
	port.Open = true
	return port
}

func (f fixture) reserve(
	t *testing.T,
	owner string,
	requests ...domainNetbridge.PortRequest,
) {
	t.Helper()
	require.NoError(t, f.Reserve(context.Background(), owner, requests))
}

func (f fixture) expose(
	t *testing.T,
	owner string,
	names ...string,
) {
	t.Helper()
	require.NoError(t, f.Expose(context.Background(), owner, names))
}

func (f fixture) ports(
	t *testing.T,
	owner string,
) []domainNetbridge.ReservedPort {
	t.Helper()
	ports, err := f.Ports(context.Background(), owner)
	require.NoError(t, err)
	return ports
}

func (f fixture) tick() {
	f.ticks <- *f.now
	synctest.Wait()
}

func inBubble(
	run func(t *testing.T),
) func(t *testing.T) {
	return func(t *testing.T) { synctest.Test(t, run) }
}

func asksOpen(
	number int,
) string {
	return fmt.Sprintf("open %d tcp for 1h0m0s", number)
}

func asksClose(
	number int,
) string {
	return fmt.Sprintf("close %d tcp", number)
}

func TestReserve_OpensNothing(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)

	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
	assert.Empty(t, f.router.Asked())
}

func TestReserve_SameNameKeepsItsNumber(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.reserve(t, game, tcp("GAME_PORT", free[1]))
	f.reserve(t, game, tcp("GAME_PORT", 0))

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestReserve_NumberOfAnotherOwner_GetsAnotherOne(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.reserve(t, database, tcp("DATABASE_PORT", free[0]))

	got := f.ports(t, database)
	require.Len(t, got, 1)
	assert.NotEqual(t, free[0], got[0].Number)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestReserve_AnotherProtocol_ReservesItAgain(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.reserve(t, game, domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP})

	assert.Equal(t, []domainNetbridge.ReservedPort{
		{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP, Number: free[0]},
	}, f.ports(t, game))
}

func TestReserve_OneThatFails_KeepsTheRest(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)

	err := f.Reserve(context.Background(), game, []domainNetbridge.PortRequest{
		tcp("BROKEN", 99999),
		tcp("GAME_PORT", free[0]),
	})

	require.ErrorIs(t, err, netbridge.ErrPortOutOfRange)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestReserve_Concurrent_NeverHandsOutAPortTwice(
	t *testing.T,
) {
	f := newFixture(t)
	const owners = 16
	failed := make([]error, owners)
	var wg sync.WaitGroup
	for i := range owners {
		wg.Go(func() {
			failed[i] = f.Reserve(context.Background(), strconv.Itoa(i), []domainNetbridge.PortRequest{tcp("GAME_PORT", 0)})
		})
	}
	wg.Wait()

	require.NoError(t, errors.Join(failed...))
	numbers := make(map[int]struct{})
	for i := range owners {
		numbers[f.ports(t, strconv.Itoa(i))[0].Number] = struct{}{}
	}
	assert.Len(t, numbers, owners)
}

func TestReserve_ReadModelBehindTheEvents_LeavesWhatIsTaken(
	t *testing.T,
) {
	events, snapshots := asynxstore.New(), asynxstore.NewSnapshots()
	free := netbridge.FreePorts(t, 1)
	newFixture(t, over(events, snapshots)).reserve(t, game, tcp("GAME_PORT", free[0]))

	restarted := newFixture(t, over(events, snapshots))
	restarted.reserve(t, database, tcp("DATABASE_PORT", free[0]))

	assert.NotEqual(t, free[0], restarted.ports(t, database)[0].Number)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, restarted.ports(t, game))
}

func TestExpose_OpensExactlyWhatIsNamed(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))

	f.expose(t, game, "GAME_PORT")
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())
	assert.ElementsMatch(t, []domainNetbridge.ReservedPort{
		open("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1]),
	}, f.ports(t, game))

	f.expose(t, game, "ADMIN_PORT")
	assert.ElementsMatch(t, []string{asksClose(free[0]), asksOpen(free[1])}, f.router.Asked())
	assert.ElementsMatch(t, []domainNetbridge.ReservedPort{
		reserved("GAME_PORT", free[0]), open("ADMIN_PORT", free[1]),
	}, f.ports(t, game))

	f.expose(t, game, "ADMIN_PORT")
	assert.Empty(t, f.router.Asked(), "asking twice changes nothing")

	f.expose(t, game)
	assert.Equal(t, []string{asksClose(free[1])}, f.router.Asked())
	assert.ElementsMatch(t, []domainNetbridge.ReservedPort{
		reserved("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1]),
	}, f.ports(t, game))
}

func TestExpose_LeavesOtherOwnersAlone(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 2)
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
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.router.Refuse(errRouter)

	f.expose(t, game, "GAME_PORT")
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))

	f.router.Refuse(nil)
	f.expose(t, game, "GAME_PORT")
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
	assert.Equal(t, []string{asksOpen(free[0]), asksOpen(free[0])}, f.router.Asked())
}

func TestExpose_ForwardingOff_AsksNoRouter(
	t *testing.T,
) {
	events, snapshots := asynxstore.New(), asynxstore.NewSnapshots()
	readModel := store.NewPortMemory()
	stores := func(b *netbridge.Builder) {
		b.WithEventStore(events).WithSnapshotStore(snapshots).WithStore(readModel)
	}
	free := netbridge.FreePorts(t, 1)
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

func TestRelease_ClosesAndFreesTheNumbers(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	require.NoError(t, f.Release(context.Background(), game))
	require.NoError(t, f.Release(context.Background(), game))

	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())
	assert.Empty(t, f.ports(t, game))
	f.reserve(t, database, tcp("DATABASE_PORT", free[0]))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("DATABASE_PORT", free[0])}, f.ports(t, database))
}

func TestReassign_KeepsNumbersAndWhatIsOpen(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	require.NoError(t, f.Reassign(context.Background(), game, nightly))
	require.NoError(t, f.Reassign(context.Background(), game, nightly))

	assert.Empty(t, f.router.Asked())
	assert.Empty(t, f.ports(t, game))
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, nightly))
}

func TestRenewal(
	t *testing.T,
) {
	t.Run("once when it starts and at every tick", inBubble(renewsAtStartAndAtEveryTick))
	t.Run("a failed one closes the port only when its lease is over", inBubble(failsUntilTheLeaseIsOver))
	t.Run("a port that was closed meanwhile stays closed", inBubble(leavesClosedPortsClosed))
}

func renewsAtStartAndAtEveryTick(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	f.StartRenewal(context.Background())
	synctest.Wait()
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())

	f.tick()
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())
}

func failsUntilTheLeaseIsOver(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	synctest.Wait()
	f.router.Refuse(errRouter)

	*f.now = f.now.Add(30 * time.Minute)
	f.tick()
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))

	*f.now = f.now.Add(30 * time.Minute)
	f.tick()
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))

	f.router.Refuse(nil)
	f.tick()
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
}

func leavesClosedPortsClosed(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.StartRenewal(context.Background())
	synctest.Wait()
	f.expose(t, game)
	f.router.Asked()

	f.tick()

	assert.Empty(t, f.router.Asked())
}

func TestRestart_OpenPortsAreOpenedAgainAndClosedOnesAreNot(
	t *testing.T,
) {
	dir := t.TempDir()
	free := netbridge.FreePorts(t, 2)
	before := newFixture(t, onDisk(t, dir))
	before.reserve(t, game, tcp("GAME_PORT", free[0]))
	before.reserve(t, database, tcp("DATABASE_PORT", free[1]))
	before.expose(t, game, "GAME_PORT")
	before.expose(t, database, "DATABASE_PORT")
	require.NoError(t, before.Shutdown(context.Background()))
	before.router.Asked()

	after := newFixture(t, onDisk(t, dir))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, after.ports(t, game))
	after.expose(t, database)
	assert.Equal(t, []string{asksClose(free[1])}, after.router.Asked())
	after.StartRenewal(context.Background())
	after.ticks <- *after.now
	after.ticks <- *after.now
	require.NoError(t, after.StopRenewal(context.Background()))

	assert.Empty(t, before.router.Asked(), "Shutdown leaves the router as it is")
	assert.Subset(t, []string{asksOpen(free[0])}, after.router.Asked())
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, after.ports(t, game))
}

func TestReserve_PortOfAnEarlierVersion_GetsItsName(
	t *testing.T,
) {
	dir := t.TempDir()
	free := netbridge.FreePorts(t, 2)
	allocateAsEarlier(t, dir, free[0], game)
	f := newFixture(t, onDisk(t, dir))

	f.reserve(t, database, tcp("DATABASE_PORT", free[0]))
	assert.NotEqual(t, free[0], f.ports(t, database)[0].Number)

	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestStoresThatFail(
	t *testing.T,
) {
	broken := errors.New("disk gone")
	f := newFixture(t, func(b *netbridge.Builder) { b.WithStore(&mocks.BrokenReadModel{Err: broken}) })
	ctx := context.Background()

	_, err := f.Ports(ctx, game)
	require.ErrorIs(t, err, broken)
	require.ErrorIs(t, f.Reserve(ctx, game, []domainNetbridge.PortRequest{tcp("GAME_PORT", 0)}), broken)
	require.ErrorIs(t, f.Expose(ctx, game, nil), broken)
	require.ErrorIs(t, f.Release(ctx, game), broken)
	require.ErrorIs(t, f.Reassign(ctx, game, nightly), broken)
	f.StartRenewal(ctx)
	f.ticks <- *f.now
	require.NoError(t, f.StopRenewal(ctx))
	assert.Empty(t, f.router.Asked())
}

func TestShutdown_TakesNothingMore(
	t *testing.T,
) {
	f := newFixture(t)
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	require.NoError(t, f.Shutdown(context.Background()))

	ctx := context.Background()
	require.Error(t, f.Reserve(ctx, database, []domainNetbridge.PortRequest{tcp("DATABASE_PORT", 0)}))
	require.Error(t, f.Expose(ctx, game, []string{"GAME_PORT"}))
	require.Error(t, f.Reassign(ctx, game, nightly))
	require.Error(t, f.Release(ctx, game))
}

type silentRouter struct {
	mocks.Router
	asked    chan struct{}
	answered chan struct{}
}

func (s *silentRouter) Forward(
	context.Context,
	int,
	domainNetbridge.Protocol,
	time.Duration,
) error {
	s.asked <- struct{}{}
	<-s.answered
	return nil
}

func TestShutdown_WithARouterThatDoesNotAnswer(
	t *testing.T,
) {
	t.Run("leaves time for the ports to be written", inBubble(endsInParts))
}

func endsInParts(
	t *testing.T,
) {
	silent := &silentRouter{asked: make(chan struct{}, 1), answered: make(chan struct{})}
	f := newFixture(t, func(b *netbridge.Builder) { b.WithStrategies([]strategies.Strategy{silent}) })
	free := netbridge.FreePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	exposing, giveUp := context.WithCancel(context.Background())
	exposed := make(chan error, 1)
	go func() { exposed <- f.Expose(exposing, game, []string{"GAME_PORT"}) }()
	<-silent.asked
	giveUp()
	require.NoError(t, <-exposed)
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	began := time.Now()

	require.ErrorIs(t, f.Shutdown(ctx), context.DeadlineExceeded)

	assert.Equal(t, 4*time.Second, time.Since(began), "a quarter of the time, for the answer that never came")
	close(silent.answered)
}

type interruptingRouter struct {
	mocks.Router
	interrupt context.CancelFunc
}

func (r *interruptingRouter) Forward(
	ctx context.Context,
	port int,
	protocol domainNetbridge.Protocol,
	lease time.Duration,
) error {
	defer r.interrupt()
	return r.Router.Forward(ctx, port, protocol, lease)
}

func (r *interruptingRouter) Reverse(
	ctx context.Context,
	port int,
	protocol domainNetbridge.Protocol,
) error {
	defer r.interrupt()
	return r.Router.Reverse(ctx, port, protocol)
}

func TestExpose_InterruptedWhileClosing_StaysRecordedAsOpen(
	t *testing.T,
) {
	dir := t.TempDir()
	free := netbridge.FreePorts(t, 1)
	closing, interrupt := context.WithCancel(context.Background())
	router := &interruptingRouter{interrupt: func() {}}
	before := newFixture(t, onDisk(t, dir), func(b *netbridge.Builder) { b.WithStrategies([]strategies.Strategy{router}) })
	before.reserve(t, game, tcp("GAME_PORT", free[0]))
	before.expose(t, game, "GAME_PORT")
	router.interrupt = interrupt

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
	free := netbridge.FreePorts(t, 2)
	renewing, interrupt := context.WithCancel(context.Background())
	router := &interruptingRouter{interrupt: func() {}}
	f := newFixture(t, func(b *netbridge.Builder) { b.WithStrategies([]strategies.Strategy{router}) })
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "GAME_PORT", "ADMIN_PORT")
	router.Asked()
	router.interrupt = interrupt

	f.StartRenewal(renewing)
	<-renewing.Done()
	require.NoError(t, f.StopRenewal(context.Background()))
	require.NoError(t, f.Shutdown(context.Background()))

	assert.Len(t, router.Asked(), 1)
}

func onDisk(
	t *testing.T,
	dir string,
) func(b *netbridge.Builder) {
	t.Helper()
	events, err := sqlite.NewEventStore(filepath.Join(dir, "events.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = events.Close() })
	snapshots, err := sqlite.NewSnapshotStore(filepath.Join(dir, "snapshots.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = snapshots.Close() })
	return func(b *netbridge.Builder) {
		b.WithEventStore(events).WithSnapshotStore(snapshots).WithDatabasePath(filepath.Join(dir, "ports.db"))
	}
}
