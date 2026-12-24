package netbridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/char2cs/asynx"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

func inMemory() *Builder {
	return New().WithEventStore(asynxstore.New()).WithSnapshotStore(asynxstore.NewSnapshots())
}

func TestBuild_WithoutAStore_Fails(
	t *testing.T,
) {
	notADir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notADir, []byte("x"), 0o600))
	testCases := []struct {
		name    string
		builder *Builder
		want    string
	}{
		{name: "events", builder: New(), want: "missing EventStore"},
		{name: "snapshots", builder: New().WithEventStore(asynxstore.New()), want: "missing SnapshotStore"},
		{name: "ports", builder: inMemory().WithDatabasePath(filepath.Join(notADir, "ports.db")), want: "port sqlite"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.builder.Build(context.Background())

			require.ErrorIs(t, err, ErrBuildFailed)
			assert.ErrorContains(t, err, tc.want)
		})
	}
}

func TestBuild_Defaults(
	t *testing.T,
) {
	b := New()

	start, end := b.resolvePortRange()

	assert.Equal(t, config.GetNetbridge().EphemeralPortStart, start)
	assert.Equal(t, config.GetNetbridge().EphemeralPortEnd, end)
	assert.Equal(t, config.GetNetbridge().Enabled, b.resolveForwarding())
	assert.Equal(t, time.Hour, b.resolveLease())
}

func TestBuild_WithStore_IsNotClosedByShutdown(
	t *testing.T,
) {
	readModel := mocks.NewStubReadModel()
	nb, err := inMemory().
		WithStore(readModel).
		WithDatabasePath(filepath.Join(t.TempDir(), "ports.db")).
		Build(context.Background())
	require.NoError(t, err)

	require.NoError(t, nb.Shutdown(context.Background()))

	assert.False(t, readModel.Closed)
}

func TestBuild_WithDatabasePath_IsClosedByShutdown(
	t *testing.T,
) {
	nb, err := inMemory().WithDatabasePath(filepath.Join(t.TempDir(), "ports.db")).Build(context.Background())
	require.NoError(t, err)

	require.NoError(t, nb.Shutdown(context.Background()))

	_, err = nb.Ports(context.Background(), "owner")
	require.Error(t, err)
}

func TestBuild_WithEphemeralPortRange(
	t *testing.T,
) {
	nb, err := inMemory().WithEphemeralPortRange(50200, 50300).Build(context.Background())
	require.NoError(t, err)

	require.NoError(t, nb.Reserve(context.Background(), "owner", []netbridge.PortRequest{
		{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP},
	}))

	reserved, err := nb.Ports(context.Background(), "owner")
	require.NoError(t, err)
	require.Len(t, reserved, 1)
	assert.GreaterOrEqual(t, reserved[0].Number, 50200)
	assert.LessOrEqual(t, reserved[0].Number, 50300)
}

type silentRouter struct {
	mocks.Router
}

func (*silentRouter) Available(
	ctx context.Context,
) bool {
	<-ctx.Done()
	return false
}

func TestDiscoverStrategies_LeavesOutOneThatNeverAnswers(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		answering := &mocks.Router{}
		b := New().WithStrategies([]strategies.Strategy{&silentRouter{}, answering})

		assert.Equal(t, []strategies.Strategy{answering}, b.discoverStrategies(context.Background()))
	})
}

func TestOpenTicker_TicksAtHalfTheLease(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()

		ticks, stop := New().openTicker(time.Hour)
		defer stop()

		assert.Equal(t, 30*time.Minute, (<-ticks).Sub(started))
	})
}

func TestReserve_MoreTakenPortsThanAttempts(
	t *testing.T,
) {
	events, snapshots := asynxstore.New(), asynxstore.NewSnapshots()
	ax, err := asynx.New[ports.PortAllocation]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	var failed error
	for port := testEphemeralPortStart; port < testEphemeralPortStart+maxAllocateAttempts+40; port++ {
		_, err = ax.Send(context.Background(), commands.AllocatePort{Port: port, OwnerKey: strconv.Itoa(port)})
		failed = errors.Join(failed, err)
	}
	require.NoError(t, failed)
	nb, err := New().
		WithEventStore(events).
		WithSnapshotStore(snapshots).
		WithStore(store.NewPortMemory()).
		WithEphemeralPortRange(testEphemeralPortStart, testEphemeralPortStart+maxAllocateAttempts+39).
		Build(context.Background())
	require.NoError(t, err)

	err = nb.Reserve(context.Background(), "owner", []netbridge.PortRequest{
		{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP},
	})

	require.ErrorIs(t, err, ErrNoPortAvailable)
}
