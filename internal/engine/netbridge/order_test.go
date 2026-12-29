package netbridge_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

func texts(
	numbers ...int,
) []string {
	written := make([]string, len(numbers))
	for i, number := range numbers {
		written[i] = strconv.Itoa(number)
	}
	return written
}

func ordering(
	gamePort int,
	backupPort int,
	needed ...string,
) domainNetbridge.PortOrder {
	return domainNetbridge.PortOrder{
		Owner: game,
		Declared: []domainNetbridge.PortDef{
			{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolTCP, Default: gamePort, Required: true},
			{Name: "BACKUP_PORT", Protocol: domainNetbridge.ProtocolTCP, Default: backupPort},
		},
		Needed: needed,
	}
}

func (f fixture) numbers(
	t *testing.T,
) map[string]string {
	t.Helper()
	numbers := map[string]string{}
	for _, port := range f.ports(t, game) {
		numbers[port.Name] = strconv.Itoa(port.Number)
	}
	return numbers
}

func TestOrder_ReservesWhatIsNeededOrChosen(
	t *testing.T,
) {
	free := freePorts(t, 4)
	at := texts(free...)
	testCases := []struct {
		name   string
		needed []string
		stored map[string]string
		chosen map[string]string
		want   map[string]string
	}{
		{name: "nothing", want: map[string]string{}},
		{name: "the default of what is needed", needed: []string{"GAME_PORT"}, want: map[string]string{"GAME_PORT": at[0]}},
		{name: "the number an earlier run had", needed: []string{"GAME_PORT"}, stored: map[string]string{"GAME_PORT": at[2]}, want: map[string]string{"GAME_PORT": at[2]}},
		{name: "the number a person chose", needed: []string{"GAME_PORT"}, stored: map[string]string{"GAME_PORT": at[2]}, chosen: map[string]string{"GAME_PORT": at[3]}, want: map[string]string{"GAME_PORT": at[3]}},
		{name: "one that isn't needed but chosen", needed: []string{"GAME_PORT"}, chosen: map[string]string{"BACKUP_PORT": at[3]}, want: map[string]string{"GAME_PORT": at[0], "BACKUP_PORT": at[3]}},
		{name: "one that is left empty", needed: []string{"GAME_PORT"}, chosen: map[string]string{"GAME_PORT": ""}, want: map[string]string{"GAME_PORT": at[0]}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			order := ordering(free[0], free[1], tc.needed...)
			order.Stored, order.Chosen = tc.stored, tc.chosen

			planned, err := f.Preview(t.Context(), order)
			require.NoError(t, err)
			assert.Empty(t, f.numbers(t), "a look ahead reserves nothing")
			told, err := f.Netbridge.Reserve(t.Context(), order)

			require.NoError(t, err)
			assert.Equal(t, tc.want, told)
			assert.Equal(t, tc.want, planned)
			assert.Equal(t, tc.want, f.numbers(t))
		})
	}
}

func TestOrder_TheNumberToldIsTheNumberHeld(
	t *testing.T,
) {
	free := freePorts(t, 4)
	at := texts(free...)
	testCases := []struct {
		name      string
		inUse     []string
		isRunning bool
		want      map[string]string
	}{
		{name: "not running, so both move", want: map[string]string{"GAME_PORT": at[2], "BACKUP_PORT": at[3]}},
		{name: "one is in use", inUse: []string{"GAME_PORT"}, isRunning: true, want: map[string]string{"GAME_PORT": at[0], "BACKUP_PORT": at[3]}},
		{name: "both stay", inUse: []string{"GAME_PORT", "BACKUP_PORT"}, want: map[string]string{"GAME_PORT": at[0], "BACKUP_PORT": at[1]}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("BACKUP_PORT", free[1]))
			order := ordering(free[0], free[1], "GAME_PORT")
			order.InUse, order.IsRunning = tc.inUse, tc.isRunning
			order.Chosen = map[string]string{"GAME_PORT": at[2], "BACKUP_PORT": at[3]}

			told, err := f.Netbridge.Reserve(t.Context(), order)

			require.NoError(t, err)
			assert.Equal(t, tc.want, told)
			assert.Equal(t, tc.want, f.numbers(t))
		})
	}
}

func TestOrder_AHeldNumberThatAnotherProgramHasNow(
	t *testing.T,
) {
	free := freePorts(t, 3)
	at := texts(free...)
	testCases := []struct {
		name      string
		isRunning bool
		chosen    string
		want      string
		isTaken   bool
	}{
		{name: "not running", isTaken: true},
		{name: "beside a running arrow", isRunning: true, want: at[1]},
		{name: "beside a running arrow, the same number chosen", isRunning: true, chosen: at[1], want: at[1]},
		{name: "beside a running arrow, another number chosen", isRunning: true, chosen: at[2], want: at[2]},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.reserve(t, game, tcp("BACKUP_PORT", free[1]))
			listenOn(t, free[1])
			order := ordering(free[0], free[1], "BACKUP_PORT")
			order.IsRunning, order.Chosen = tc.isRunning, map[string]string{"BACKUP_PORT": tc.chosen}

			told, err := f.Netbridge.Reserve(t.Context(), order)

			_, isTaken := errors.AsType[*domainNetbridge.PortTakenError](err)
			assert.Equal(t, tc.isTaken, isTaken)
			assert.Equal(t, tc.want, told["BACKUP_PORT"])
		})
	}
}

func TestOrder_ANumberInUseIsNeverTried(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	listenOn(t, free[0])
	order := ordering(free[0], free[1], "GAME_PORT")
	order.InUse = []string{"GAME_PORT", "BACKUP_PORT"}

	told, err := f.Netbridge.Reserve(t.Context(), order)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GAME_PORT": strconv.Itoa(free[0])}, told)
}

func TestPreview_ATakenNumberThatNobodyChose_IsNoRefusal(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 2)
	listenOn(t, free[0])

	_, err := f.Preview(t.Context(), ordering(free[0], free[1], "GAME_PORT"))

	require.NoError(t, err)
}

func TestOrder_AChosenNumberThatCannotBeHad(
	t *testing.T,
) {
	free := freePorts(t, 3)
	listenOn(t, free[2])
	for _, name := range []string{"GAME_PORT", "BACKUP_PORT"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			order := ordering(free[0], free[1], "BACKUP_PORT")
			order.Chosen = map[string]string{name: strconv.Itoa(free[2])}

			_, reserved := f.Netbridge.Reserve(t.Context(), order)
			_, previewed := f.Preview(t.Context(), order)

			want := &domainNetbridge.PortTakenError{Name: name, Number: free[2]}
			assert.Equal(t, want, takenIn(t, reserved))
			assert.Equal(t, want, takenIn(t, previewed))
			assert.Empty(t, f.numbers(t))
		})
	}
}

func TestPreview_ANumberThatChangesWhileTheArrowRuns_IsChecked(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 3)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	listenOn(t, free[2])
	order := ordering(free[0], free[1], "GAME_PORT")
	order.InUse, order.IsRunning = []string{"GAME_PORT"}, true
	order.Chosen = map[string]string{"GAME_PORT": strconv.Itoa(free[2])}

	_, err := f.Preview(t.Context(), order)

	assert.Equal(t, &domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: free[2]}, takenIn(t, err))
}

func TestOrder_AValueThatIsNoNumber(
	t *testing.T,
) {
	for _, value := range []string{"minecraft", "0", "-1", "65536"} {
		t.Run(value, func(t *testing.T) {
			f, free := newFixture(t), freePorts(t, 2)
			order := ordering(free[0], free[1], "GAME_PORT")
			order.Chosen = map[string]string{"GAME_PORT": value}

			_, reserved := f.Netbridge.Reserve(t.Context(), order)
			_, previewed := f.Preview(t.Context(), order)

			for _, err := range []error{reserved, previewed} {
				require.EqualError(t, err, fmt.Sprintf("GAME_PORT must be a port number from 1 to 65535, not %q", value))
			}
			assert.Empty(t, f.numbers(t))
		})
	}
}

func TestOrder_NamesOnlyWhatIsStillDeclared(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 3)
	f.reserve(t, game, tcp("GAME_PORT", free[0]), tcp("NO_LONGER_DECLARED", free[2]))

	told, err := f.Netbridge.Reserve(t.Context(), ordering(free[0], free[1], "BACKUP_PORT"))

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GAME_PORT": strconv.Itoa(free[0]), "BACKUP_PORT": strconv.Itoa(free[1])}, told)
}

func TestOrder_NoNumberIsLeft(
	t *testing.T,
) {
	free := freePorts(t, 1)
	listenOn(t, free[0])
	testCases := []struct {
		name string
		want error
	}{
		{name: "GAME_PORT", want: netbridge.ErrNoPortAvailable},
		{name: "BACKUP_PORT"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, func(b *netbridge.Builder) { b.WithEphemeralPortRange(free[0], free[0]) })

			told, err := f.Netbridge.Reserve(t.Context(), ordering(0, 0, tc.name))

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, told)
		})
	}
}

func TestOrder_UnreadableReservations(
	t *testing.T,
) {
	broken := errors.New("disk gone")
	order := ordering(0, 0, "GAME_PORT")
	order.Chosen = map[string]string{"BACKUP_PORT": "9000"}
	asked := map[string]func(ctx context.Context, bridge netbridge.Netbridge) error{
		"reserving": func(ctx context.Context, bridge netbridge.Netbridge) error {
			_, err := bridge.Reserve(ctx, order)
			return err
		},
		"looking ahead": func(ctx context.Context, bridge netbridge.Netbridge) error {
			_, err := bridge.Preview(ctx, order)
			return err
		},
	}
	for name, ask := range asked {
		t.Run(name, func(t *testing.T) {
			for read := int64(1); read <= 2; read++ {
				readModel := &mocks.FailingReadModel{PortStore: store.NewPortMemory(), Err: broken}
				readModel.FailAtRead(read)
				f := newFixture(t, func(b *netbridge.Builder) { b.WithStore(readModel) })

				require.ErrorIs(t, ask(t.Context(), f.Netbridge), broken)
			}
		})
	}
}

func TestExposure_OfTheService(
	t *testing.T,
) {
	t.Run("the last one wins, and Release forgets it", inBubble(followsTheLastOne))
	t.Run("Shutdown waits for what is being closed", inBubble(closesBeforeItEnds))
}

func followsTheLastOne(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))

	f.Netbridge.Expose(t.Context(), game, []string{"GAME_PORT"})
	synctest.Wait()
	assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())
	f.Netbridge.Expose(t.Context(), game, nil)
	require.NoError(t, f.Settle(t.Context(), game))
	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())

	require.NoError(t, f.Release(t.Context(), game))
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.Netbridge.Expose(t.Context(), game, nil)
	synctest.Wait()
	assert.Equal(t, []heldPort{reserved("GAME_PORT", free[0])}, f.ports(t, game))
}

func closesBeforeItEnds(
	t *testing.T,
) {
	f, free := newFixture(t), freePorts(t, 1)
	f.reserve(t, game, tcp("GAME_PORT", free[0]))
	f.expose(t, game, "GAME_PORT")
	f.router.Asked()

	f.Netbridge.Expose(t.Context(), game, nil)
	require.NoError(t, f.Shutdown(t.Context()))

	assert.Equal(t, []string{asksClose(free[0])}, f.router.Asked())
}

func TestStart_OutlivesTheContextItWasGiven(
	t *testing.T,
) {
	inBubble(func(t *testing.T) {
		f, free := newFixture(t), freePorts(t, 1)
		f.reserve(t, game, ports.Request{Name: "GAME_PORT", Protocol: domainNetbridge.ProtocolTCP, Preferred: free[0]})
		f.expose(t, game, "GAME_PORT")
		f.router.Asked()
		over, cancel := context.WithCancel(t.Context())

		f.Start(over)
		cancel()
		f.tickAfter(netbridge.DefaultLease)

		assert.Equal(t, []string{asksOpen(free[0])}, f.router.Asked())
	})(t)
}
