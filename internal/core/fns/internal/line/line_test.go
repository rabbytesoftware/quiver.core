package line_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/internal/line"
)

type waiter struct {
	seat  line.Seat
	err   error
	moved int
}

func join(
	ctx context.Context,
	l line.Line,
	owner string,
) *waiter {
	w := &waiter{}
	go func() { w.seat, w.err = l.Take(ctx, owner, func() { w.moved++ }) }()
	synctest.Wait()
	return w
}

func places(
	l line.Line,
) []string {
	var owners []string
	for _, turn := range l.Turns() {
		owners = append(owners, turn.Owner+" "+string(turn.State))
	}
	return owners
}

func TestLine_OneAtATime_InTheOrderTheyCame(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		a, b, c := join(t.Context(), l, "a"), join(t.Context(), l, "b"), join(t.Context(), l, "c")
		require.NotNil(t, a.seat)
		require.Nil(t, b.seat)
		assert.Equal(t, []string{"a loading", "b waiting", "c waiting"}, places(l))

		a.seat.Leave()
		synctest.Wait()

		require.NotNil(t, b.seat)
		require.Nil(t, c.seat)
		assert.Equal(t, []string{"b loading", "c waiting"}, places(l))
		assert.Equal(t, []int{0, 2, 2}, []int{a.moved, b.moved, c.moved})
		b.seat.Leave()
		synctest.Wait()
		c.seat.Leave()
		c.seat.Leave()
		assert.Empty(t, l.Turns())
	})
}

func TestLine_WhoIsCancelledWhileWaiting_LeavesAtOnce(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		a := join(t.Context(), l, "a")
		ctx, cancel := context.WithCancel(t.Context())
		b, c := join(ctx, l, "b"), join(t.Context(), l, "c")

		cancel()
		synctest.Wait()

		require.ErrorIs(t, b.err, context.Canceled)
		assert.Equal(t, []string{"a loading", "c waiting"}, places(l))
		a.seat.Leave()
		synctest.Wait()
		require.NotNil(t, c.seat)
		c.seat.Leave()
	})
}

func TestLine_TheSameOwnerTwice_WaitsLikeAnybody(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		first, second := join(t.Context(), l, "a"), join(t.Context(), l, "a")

		first.seat.Leave()
		synctest.Wait()

		require.NotNil(t, second.seat)
		second.seat.Leave()
		assert.Empty(t, l.Turns())
	})
}

func TestLine_Report_IsWhatTurnsSay(
	t *testing.T,
) {
	l := line.New()
	seat, err := l.Take(t.Context(), "a", func() {})
	require.NoError(t, err)

	seat.Report(5, new(int64(10)))

	assert.Equal(t, []line.Turn{{Owner: "a", State: line.Loading, Received: 5, Total: new(int64(10))}}, l.Turns())
}
