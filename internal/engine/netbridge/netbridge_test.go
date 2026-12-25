package netbridge_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

func TestRelease(
	t *testing.T,
) {
	t.Run("closes and frees the numbers", inBubble(closesAndFreesTheNumbers))
	t.Run("a number the router still has open is given to no one", inBubble(keepsANumberUntilItIsClosed))
}

func closesAndFreesTheNumbers(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	require.NoError(t, f.Release(context.Background(), game))
	require.NoError(t, f.Release(context.Background(), game))
	synctest.Wait()

	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())
	assert.Empty(t, f.ports(t, game))
	f.reserve(t, database, chosen("DATABASE_PORT", free[0]), chosen("CACHE_PORT", free[1]))
}

func keepsANumberUntilItIsClosed(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Refuse(errRouter)

	require.NoError(t, f.Release(context.Background(), game))
	synctest.Wait()

	assert.Empty(t, f.ports(t, game))
	f.reserve(t, database, tcp("DATABASE_PORT", free[0]))
	assert.NotEqual(t, free[0], f.ports(t, database)[0].Number)
}

func TestReassign_KeepsNumbersAndWhatIsOpen(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	require.NoError(t, f.Reassign(context.Background(), game, nightly))
	require.NoError(t, f.Reassign(context.Background(), game, nightly))

	assert.Empty(t, f.router.Asked())
	assert.Empty(t, f.ports(t, game))
	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, nightly))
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
	require.ErrorIs(t, f.CheckNumbers(ctx, game, []domainNetbridge.PortRequest{chosen("GAME_PORT", 9000)}), broken)
	require.ErrorIs(t, f.Expose(ctx, game, nil), broken)
	require.ErrorIs(t, f.Release(ctx, game), broken)
	require.ErrorIs(t, f.Reassign(ctx, game, nightly), broken)
	f.StartRenewal(ctx)
	f.ticks <- *f.now
	require.NoError(t, f.StopRenewal(ctx))
	assert.Empty(t, f.router.Asked())
}

func TestStoreThatFailsOnce_IsReportedAndTheNextTryWorks(
	t *testing.T,
) {
	free := freePorts(t, 2)
	exposing := func(names ...string) func(f fixture) error {
		return func(f fixture) error { return f.Expose(context.Background(), game, names) }
	}
	reserving := func(request domainNetbridge.PortRequest) func(f fixture) error {
		return func(f fixture) error {
			return f.Reserve(context.Background(), game, []domainNetbridge.PortRequest{request})
		}
	}
	udp := domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP}
	testCases := []struct {
		name string
		try  func(f fixture) error
		want []domainNetbridge.ReservedPort
	}{
		{name: "opening", try: exposing("GAME_PORT"), want: []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}},
		{name: "closing", try: exposing(), want: []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}},
		{name: "moving", try: reserving(chosen("GAME_PORT", free[1])), want: []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[1])}},
		{name: "changing its protocol", try: reserving(udp), want: []domainNetbridge.ReservedPort{{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP, Number: free[0]}}},
		{name: "adding", try: reserving(tcp("ADMIN_PORT", free[1])), want: []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0]), reserved("ADMIN_PORT", free[1])}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			failsAtEveryRead(t, free[0], tc.try, tc.want)
		})
	}
}

func failsAtEveryRead(
	t *testing.T,
	number int,
	try func(f fixture) error,
	want []domainNetbridge.ReservedPort,
) {
	t.Helper()
	broken := errors.New("disk gone")
	failed := true
	for read := int64(1); failed; read++ {
		readModel := &mocks.FailingReadModel{PortStore: store.NewPortMemory(), Err: broken}
		f := newFixture(t, func(b *netbridge.Builder) { b.WithStore(readModel) })
		f.reserve(t, game, tcp("GAME_PORT", number))
		readModel.FailAtRead(read)

		err := try(f)

		failed = readModel.HasFailed()
		assert.Equal(t, failed, errors.Is(err, broken), "read %d: %v", read, err)
		readModel.FailAtRead(1000)
		require.NoError(t, try(f))
		assert.Equal(t, want, f.ports(t, game), "read %d", read)
	}
}

func TestShutdown_TakesNothingMore(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))
	f.expose(t, game, "ADMIN_PORT")

	require.NoError(t, f.Shutdown(context.Background()))

	ctx := context.Background()
	require.Error(t, f.Reserve(ctx, database, []domainNetbridge.PortRequest{tcp("DATABASE_PORT", 0)}))
	require.Error(t, f.Expose(ctx, game, []string{"GAME_PORT"}))
	require.ErrorIs(t, f.Expose(ctx, game, nil), netbridge.ErrStopped)
	require.Error(t, f.Reassign(ctx, game, nightly))
	require.Error(t, f.Release(ctx, game))
}
