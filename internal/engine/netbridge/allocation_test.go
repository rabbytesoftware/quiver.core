package netbridge_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/char2cs/asynx"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func TestReserve_OpensNothing(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)

	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
	assert.Empty(t, f.router.Asked())
}

func TestReserve_WithoutANumberFromThePerson_ANameKeepsItsNumber(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.reserve(t, game, tcp("GAME_PORT", free[1]))
	f.reserve(t, game, tcp("GAME_PORT", 0))

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestReserve_ANumberFromThePerson_MovesTheReservation(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.reserve(t, game, chosen("GAME_PORT", free[1]))
	f.reserve(t, game, chosen("GAME_PORT", free[1]))
	f.expose(t, game, "GAME_PORT")

	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[1])}, f.ports(t, game))
	assert.Equal(t, []string{asksOpen(free[1])}, f.router.Asked())
	f.reserve(t, database, chosen("DATABASE_PORT", free[0]))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("DATABASE_PORT", free[0])}, f.ports(t, database))
}

func TestReserve_ANumberThatCannotBeHad_IsRefusedAndChangesNothing(
	t *testing.T,
) {
	free := freePorts(t, 5)
	own, admin, others, listened, wanted := free[0], free[1], free[2], free[3], free[4]
	listenOn(t, listened)
	testCases := []struct {
		name     string
		requests []domainNetbridge.PortRequest
		taken    domainNetbridge.PortTakenError
	}{
		{"another arrow has it", []domainNetbridge.PortRequest{chosen("GAME_PORT", others)}, domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: others}},
		{"a program listens on it", []domainNetbridge.PortRequest{chosen("GAME_PORT", listened)}, domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: listened}},
		{"another name of the arrow keeps it", []domainNetbridge.PortRequest{chosen("GAME_PORT", admin)}, domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: admin}},
		{"two names are given it", []domainNetbridge.PortRequest{chosen("GAME_PORT", wanted), chosen("ADMIN_PORT", wanted)}, domainNetbridge.PortTakenError{Name: "ADMIN_PORT", Number: wanted}},
		{"one of two", []domainNetbridge.PortRequest{chosen("GAME_PORT", wanted), chosen("ADMIN_PORT", others), tcp("BACKUP_PORT", 0)}, domainNetbridge.PortTakenError{Name: "ADMIN_PORT", Number: others}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.reserve(t, game, chosen("GAME_PORT", own), chosen("ADMIN_PORT", admin))
			f.reserve(t, database, chosen("DATABASE_PORT", others))

			err := f.Reserve(context.Background(), game, tc.requests)

			taken, isTaken := errors.AsType[*domainNetbridge.PortTakenError](err)
			require.True(t, isTaken, "%v", err)
			assert.Equal(t, tc.taken, *taken)
			assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", own), reserved("ADMIN_PORT", admin)}, f.ports(t, game))
			assert.Equal(t, []domainNetbridge.ReservedPort{reserved("DATABASE_PORT", others)}, f.ports(t, database))
		})
	}
}

func TestReserve_ANumberOutOfRange(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)

	err := f.Reserve(context.Background(), game, []domainNetbridge.PortRequest{chosen("ADMIN_PORT", 70000), tcp("GAME_PORT", free[0])})
	require.ErrorIs(t, err, netbridge.ErrPortOutOfRange)
	assert.Empty(t, f.ports(t, game))

	err = f.Reserve(context.Background(), game, []domainNetbridge.PortRequest{tcp("ADMIN_PORT", 99999), tcp("GAME_PORT", free[0])})
	require.ErrorIs(t, err, netbridge.ErrPortOutOfRange)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game), "a wrong default keeps no other port away")
}

func TestReserve_TwoNamesChangeNumbers(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("ADMIN_PORT", free[1]))

	f.reserve(t, game, chosen("GAME_PORT", free[1]), chosen("ADMIN_PORT", free[0]))

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("ADMIN_PORT", free[0]), reserved("GAME_PORT", free[1])}, f.ports(t, game))
}

func TestReserve_ThePersonsNumberComesBeforeADefault(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)

	f.reserve(t, game, tcp("ADMIN_PORT", free[0]), chosen("GAME_PORT", free[0]))

	got := f.ports(t, game)
	require.Len(t, got, 2)
	assert.Equal(t, reserved("GAME_PORT", free[0]), got[0])
	assert.Equal(t, "ADMIN_PORT", got[1].Name)
}

func TestReserve_AProgramListensOnTheHeldNumberNow(
	t *testing.T,
) {
	free := freePorts(t, 3)
	held, admin, other := free[0], free[1], free[2]
	both := domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolTCPUDP}
	testCases := []struct {
		name     string
		requests []domainNetbridge.PortRequest
	}{
		{"without a number from the person", []domainNetbridge.PortRequest{tcp("GAME_PORT", other)}},
		{"beside a number for another name", []domainNetbridge.PortRequest{tcp("GAME_PORT", other), chosen("ADMIN_PORT", other)}},
		{"with the same number from the person", []domainNetbridge.PortRequest{chosen("GAME_PORT", held)}},
		{"for another protocol", []domainNetbridge.PortRequest{both}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.reserve(t, game, tcp("GAME_PORT", held), tcp("ADMIN_PORT", admin))
			listenOn(t, held)

			err := f.Reserve(t.Context(), game, tc.requests)

			assert.Equal(t, &domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: held}, takenIn(t, err))
			assert.ElementsMatch(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", held), reserved("ADMIN_PORT", admin)}, f.ports(t, game))
		})
	}
}

func TestReserve_AProgramListensOnTheHeldNumberNow_ThePersonMovesIt(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	listenOn(t, free[0])

	f.reserve(t, game, chosen("GAME_PORT", free[1]))

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[1])}, f.ports(t, game))
}

func TestReserve_AProgramOfItsOwnListensOnAnOpenPort(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	listenOn(t, free[0])

	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestReserve_NumberOfAnotherOwner_GetsAnotherOne(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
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
	udp := domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP}
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.reserve(t, game, udp)

	assert.Equal(t, []domainNetbridge.ReservedPort{{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP, Number: free[0]}}, f.ports(t, game))
}

func withoutForwarding(
	b *netbridge.Builder,
) {
	b.WithForwarding(false)
}

func TestReserve_ForwardingOff_AnOpenNumberIsHadForAnotherProtocol(
	t *testing.T,
) {
	free := freePorts(t, 2)
	udp := func(name string, given int) domainNetbridge.PortRequest {
		return domainNetbridge.PortRequest{Name: name, Protocol: domainNetbridge.ProtocolUDP, Chosen: given}
	}
	testCases := []struct {
		name     string
		requests []domainNetbridge.PortRequest
		want     string
	}{
		{"by the name that holds it", []domainNetbridge.PortRequest{udp("GAME_PORT", 0)}, "GAME_PORT"},
		{"by a name that gets it", []domainNetbridge.PortRequest{chosen("GAME_PORT", free[1]), udp("QUERY_PORT", free[0])}, "QUERY_PORT"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			before := newFixture(t, onDisk(t, dir))
			before.reserve(t, game, tcp("GAME_PORT", free[0]))
			before.expose(t, game, "GAME_PORT")
			require.NoError(t, before.Shutdown(context.Background()))
			off := newFixture(t, onDisk(t, dir), withoutForwarding)

			require.NoError(t, off.Reserve(t.Context(), game, tc.requests))

			assert.Contains(t, off.ports(t, game), domainNetbridge.ReservedPort{Name: tc.want, Protocol: domainNetbridge.ProtocolUDP, Number: free[0]})
		})
	}
}

func TestReserve_WhatTheRouterStillHasOpen(
	t *testing.T,
) {
	t.Run("is closed when the name moves away", inBubble(closesWhatIsLeft))
	t.Run("is the arrow's again when it wants it back", inBubble(takesBackWhatIsNotClosedYet))
	t.Run("is no one else's until it is closed", inBubble(keepsWhatIsNotClosedFromOthers))
	t.Run("isn't given out for another protocol", inBubble(keepsWhatIsNotClosedFromAnotherProtocol))
	t.Run("doesn't move to change its protocol", inBubble(keepsItsNumberForAnotherProtocol))
}

func closesWhatIsLeft(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	f.reserve(t, game, chosen("GAME_PORT", free[1]))
	synctest.Wait()

	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[1])}, f.ports(t, game))
	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())
	f.reserve(t, database, chosen("DATABASE_PORT", free[0]))
}

func movedAwayUnclosed(
	t *testing.T,
	free []int,
) fixture {
	t.Helper()
	f := newFixture(t)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Refuse(errRouter)
	f.reserve(t, game, chosen("GAME_PORT", free[1]))
	synctest.Wait()
	f.router.Refuse(nil)
	f.router.Asked()
	return f
}

func takesBackWhatIsNotClosedYet(
	t *testing.T,
) {
	free := freePorts(t, 2)
	f := movedAwayUnclosed(t, free)

	f.reserve(t, game, chosen("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")

	assert.Equal(t, []domainNetbridge.ReservedPort{open("GAME_PORT", free[0])}, f.ports(t, game))
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())
}

func keepsWhatIsNotClosedFromOthers(
	t *testing.T,
) {
	free := freePorts(t, 2)
	f := movedAwayUnclosed(t, free)

	err := f.Reserve(context.Background(), database, []domainNetbridge.PortRequest{chosen("DATABASE_PORT", free[0])})

	assert.Equal(t, &domainNetbridge.PortTakenError{Name: "DATABASE_PORT", Number: free[0]}, takenIn(t, err))
}

func keepsWhatIsNotClosedFromAnotherProtocol(
	t *testing.T,
) {
	free := freePorts(t, 2)
	f := movedAwayUnclosed(t, free)
	udp := domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP, Chosen: free[0]}

	err := f.Reserve(context.Background(), game, []domainNetbridge.PortRequest{udp})

	assert.Equal(t, &domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: free[0], NotClosedYet: true}, takenIn(t, err))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[1])}, f.ports(t, game))
}

func keepsItsNumberForAnotherProtocol(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Refuse(errRouter)
	f.expose(t, game)
	udp := domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP}

	err := f.Reserve(t.Context(), game, []domainNetbridge.PortRequest{udp})

	assert.Equal(t, &domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: free[0], NotClosedYet: true}, takenIn(t, err))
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
	events, snapshots, free := asynxstore.New(), asynxstore.NewSnapshots(), freePorts(t, 1)
	newFixture(t, over(events, snapshots)).reserve(t, game, tcp("GAME_PORT", free[0]))
	restarted := newFixture(t, over(events, snapshots))

	restarted.reserve(t, database, tcp("DATABASE_PORT", free[0]))

	assert.NotEqual(t, free[0], restarted.ports(t, database)[0].Number)
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, restarted.ports(t, game))
}

func TestReserve_NoNumberIsLeft(
	t *testing.T,
) {
	const first, last = 49152, 49300
	events, snapshots := asynxstore.New(), asynxstore.NewSnapshots()
	ax, err := asynx.New[ports.PortAllocation]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	var failed error
	for port := first; port <= last; port++ {
		_, err = ax.Send(context.Background(), commands.AllocatePort{Port: port, OwnerKey: strconv.Itoa(port)})
		failed = errors.Join(failed, err)
	}
	require.NoError(t, failed)
	f := newFixture(t, over(events, snapshots), func(b *netbridge.Builder) { b.WithEphemeralPortRange(first, last) })

	err = f.Reserve(context.Background(), game, []domainNetbridge.PortRequest{tcp("GAME_PORT", 0)})

	require.ErrorIs(t, err, netbridge.ErrNoPortAvailable)
}

func TestReserve_PortOfAnEarlierVersion_GetsItsName(
	t *testing.T,
) {
	dir, free := t.TempDir(), freePorts(t, 1)
	allocateAsEarlier(t, dir, free[0], game)
	f := newFixture(t, onDisk(t, dir))
	assert.Empty(t, f.ports(t, game))

	f.reserve(t, database, tcp("DATABASE_PORT", free[0]))
	assert.NotEqual(t, free[0], f.ports(t, database)[0].Number)

	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	assert.Equal(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func TestReserve_PortOfAnEarlierVersion_WithAnotherProtocol(
	t *testing.T,
) {
	dir, free := t.TempDir(), freePorts(t, 1)
	allocateAsEarlier(t, dir, free[0], game)
	f := newFixture(t, onDisk(t, dir))

	f.reserve(t, game, domainNetbridge.PortRequest{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP, Preferred: free[0]})

	assert.Equal(t, []domainNetbridge.ReservedPort{{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolUDP, Number: free[0]}}, f.ports(t, game))
}
