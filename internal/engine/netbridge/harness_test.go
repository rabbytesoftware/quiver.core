package netbridge_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"math/rand/v2"
	"net"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/char2cs/asynx"
	"github.com/char2cs/asynx/models"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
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

func (f fixture) Reserve(
	ctx context.Context,
	owner string,
	requests []ports.Request,
) error {
	return netbridge.ReserveAll(ctx, f.Netbridge, owner, requests)
}

func (f fixture) CheckNumbers(
	ctx context.Context,
	owner string,
	requests []ports.Request,
) error {
	return netbridge.CheckNumbers(ctx, f.Netbridge, owner, requests)
}

func (f fixture) Expose(
	ctx context.Context,
	owner string,
	names []string,
) error {
	return netbridge.OpenExactly(ctx, f.Netbridge, owner, names)
}

func (f fixture) StopRenewal(
	ctx context.Context,
) error {
	return netbridge.StopRenewal(ctx, f.Netbridge)
}

func (f fixture) Ports(
	ctx context.Context,
	owner string,
) ([]netbridge.ReservedPort, error) {
	return netbridge.PortsOf(ctx, f.Netbridge, owner)
}

func over(
	events models.Store,
	snapshots models.SnapshotStore,
) func(b *netbridge.Builder) {
	return func(b *netbridge.Builder) { b.WithEventStore(events).WithSnapshotStore(snapshots) }
}

func through(
	router strategies.Strategy,
) func(b *netbridge.Builder) {
	return func(b *netbridge.Builder) { b.WithStrategies([]strategies.Strategy{router}) }
}

func onDisk(
	t *testing.T,
	dir string,
) func(b *netbridge.Builder) {
	t.Helper()
	events, snapshots := storesIn(t, dir)
	return func(b *netbridge.Builder) {
		b.WithEventStore(events).WithSnapshotStore(snapshots).WithDatabasePath(filepath.Join(dir, "ports.db"))
	}
}

func storesIn(
	t *testing.T,
	dir string,
) (models.Store, models.SnapshotStore) {
	t.Helper()
	events, err := sqlite.NewEventStore(filepath.Join(dir, "events.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = events.Close() })
	snapshots, err := sqlite.NewSnapshotStore(filepath.Join(dir, "snapshots.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = snapshots.Close() })
	return events, snapshots
}

func allocateAsEarlier(
	t *testing.T,
	dir string,
	number int,
	owner string,
) {
	t.Helper()
	events, snapshots := storesIn(t, dir)
	ax, err := asynx.New[ports.PortAllocation]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.AllocatePort{Port: number, Protocol: domainNetbridge.ProtocolTCP, OwnerKey: owner})
	require.NoError(t, err)
	require.NoError(t, ax.Shutdown(context.Background()))
	rows := events.(sqlite.Hosted).DB()
	require.NoError(t, rows.Exec("CREATE TABLE port_allocations (port integer PRIMARY KEY, protocol text, owner_key text, forwarded numeric)").Error)
	require.NoError(t, rows.Exec("INSERT INTO port_allocations VALUES (?, 'tcp', ?, true)", number, owner).Error)
}

func freePorts(
	t testing.TB,
	n int,
) []int {
	t.Helper()
	free := make([]int, 0, n)
	for number := 20000 + rand.IntN(20000); len(free) < n; number++ {
		if !netbridge.IsListenedOn(number, domainNetbridge.ProtocolTCPUDP) {
			free = append(free, number)
		}
	}
	return free
}

func listenOn(
	t *testing.T,
	number int,
) {
	t.Helper()
	listener, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", number))
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
}

func takenIn(
	t *testing.T,
	err error,
) *domainNetbridge.PortTakenError {
	t.Helper()
	taken, isTaken := errors.AsType[*domainNetbridge.PortTakenError](err)
	require.True(t, isTaken, "%v", err)
	return taken
}

func tcp(
	name string,
	preferred int,
) ports.Request {
	return ports.Request{Name: name, Protocol: domainNetbridge.ProtocolTCP, Preferred: preferred}
}

func chosen(
	name string,
	number int,
) ports.Request {
	return ports.Request{Name: name, Protocol: domainNetbridge.ProtocolTCP, Chosen: number}
}

type heldPort struct {
	netbridge.ReservedPort
	protocol domainNetbridge.Protocol
	isOpen   bool
}

func reserved(
	name string,
	number int,
) heldPort {
	return heldPort{ReservedPort: netbridge.ReservedPort{Name: name, Number: number}, protocol: domainNetbridge.ProtocolTCP}
}

func reservedForUDP(
	name string,
	number int,
) heldPort {
	port := reserved(name, number)
	port.protocol = domainNetbridge.ProtocolUDP
	return port
}

func open(
	name string,
	number int,
) heldPort {
	port := reserved(name, number)
	port.isOpen = true
	return port
}

func (f fixture) reserve(
	t *testing.T,
	owner string,
	requests ...ports.Request,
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
) []heldPort {
	t.Helper()
	reserved, err := f.Ports(context.Background(), owner)
	require.NoError(t, err)
	held := make([]heldPort, len(reserved))
	for i, port := range reserved {
		protocol, isOpen := netbridge.HeldAs(t.Context(), f.Netbridge, port.Number)
		held[i] = heldPort{ReservedPort: port, protocol: protocol, isOpen: isOpen}
	}
	return held
}

func (f fixture) tickAfter(
	d time.Duration,
) {
	synctest.Wait()
	*f.now = f.now.Add(d)
	f.ticks <- *f.now
	synctest.Wait()
}

func captureLog(
	t *testing.T,
) *bytes.Buffer {
	t.Helper()
	logged, earlier, writer, flags := &bytes.Buffer{}, slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	t.Cleanup(func() {
		slog.SetDefault(earlier)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	return logged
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
