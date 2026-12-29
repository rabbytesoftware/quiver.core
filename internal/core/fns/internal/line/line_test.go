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
	turn  context.Context
	err   error
	moved int
}

func (w *waiter) wait(
	ctx context.Context,
) {
	w.turn = nil
	go func() { w.turn, w.err = w.seat.Wait(ctx, func() { w.moved++ }) }()
	synctest.Wait()
}

func join(
	ctx context.Context,
	l line.Line,
	owner string,
) *waiter {
	w := &waiter{seat: l.Join(owner)}
	w.wait(ctx)
	return w
}

func inOrder(
	l line.Line,
) []string {
	found := map[int]string{}
	for _, owner := range []string{"a", "b", "c"} {
		if turn, isInLine := l.TurnOf(owner); isInLine {
			found[turn.Place] = owner + " " + string(turn.State)
		}
	}
	var owners []string
	for place := range len(found) {
		owners = append(owners, found[place])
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
		require.NotNil(t, a.turn)
		require.Nil(t, b.turn)
		assert.Equal(t, []string{"a loading", "b waiting", "c waiting"}, inOrder(l))

		a.seat.Leave()
		synctest.Wait()

		require.NotNil(t, b.turn)
		require.Nil(t, c.turn)
		require.Error(t, a.turn.Err())
		assert.Equal(t, []string{"b loading", "c waiting"}, inOrder(l))
		assert.Zero(t, a.moved)
		assert.Equal(t, 2, c.moved)
		b.seat.Leave()
		synctest.Wait()
		c.seat.Leave()
		c.seat.Leave()
		assert.Empty(t, inOrder(l))
	})
}

func TestLine_WhoseContextEndsWhileWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		l.Join("a")
		ctx, cancel := context.WithCancel(t.Context())
		b := join(ctx, l, "b")

		cancel()
		synctest.Wait()

		require.ErrorIs(t, b.err, context.Canceled)
		b.seat.Leave()
		assert.Equal(t, []string{"a loading"}, inOrder(l))
	})
}

func TestLine_Change(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		changes []line.Change
		want    []string
	}{
		{name: "the loading one is paused", changes: []line.Change{{Paused: new(true)}}, want: []string{"b loading", "a paused", "c waiting"}},
		{name: "and resumed it waits where it is", changes: []line.Change{{Paused: new(true)}, {Paused: new(false)}}, want: []string{"b loading", "a waiting", "c waiting"}},
		{name: "moved back it is overtaken", changes: []line.Change{{Place: new(1)}}, want: []string{"b loading", "a waiting", "c waiting"}},
		{name: "moved behind the end it is last", changes: []line.Change{{Place: new(99)}}, want: []string{"b loading", "c waiting", "a waiting"}},
		{name: "back in front it goes on", changes: []line.Change{{Place: new(2)}, {Place: new(0)}}, want: []string{"a loading", "b waiting", "c waiting"}},
		{name: "a paused one in front lets the next load", changes: []line.Change{{Paused: new(true), Place: new(0)}}, want: []string{"b loading", "a paused", "c waiting"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			l := line.New()
			for _, owner := range []string{"a", "b", "c"} {
				l.Join(owner)
			}

			for _, change := range tc.changes {
				require.NoError(t, l.Change("a", change))
			}

			assert.Equal(t, tc.want, inOrder(l))
		})
	}
}

func TestLine_Overtaken_LosesItsTurnAndGetsAnother(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		a, b := join(t.Context(), l, "a"), join(t.Context(), l, "b")
		overtaken := a.turn

		require.NoError(t, l.Change("b", line.Change{Place: new(0)}))
		synctest.Wait()

		require.ErrorIs(t, context.Cause(overtaken), line.ErrOvertaken)
		require.NotNil(t, b.turn)
		a.wait(t.Context())
		require.Nil(t, a.turn)
		b.seat.Leave()
		synctest.Wait()
		require.NotNil(t, a.turn)
		require.NoError(t, a.turn.Err())
		a.seat.Leave()
	})
}

func TestLine_AllPaused_NobodyLoads(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		a := join(t.Context(), l, "a")
		require.NoError(t, l.Change("a", line.Change{Paused: new(true)}))
		assert.Equal(t, []string{"a paused"}, inOrder(l))
		a.wait(t.Context())
		require.Nil(t, a.turn)

		require.NoError(t, l.Change("a", line.Change{Paused: new(false)}))
		synctest.Wait()

		require.NotNil(t, a.turn)
		a.seat.Leave()
	})
}

func TestLine_Cancel(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		l := line.New()
		a, b, c := join(t.Context(), l, "a"), join(t.Context(), l, "b"), join(t.Context(), l, "c")

		require.NoError(t, l.Cancel("b"))
		require.NoError(t, l.Cancel("a"))
		synctest.Wait()

		require.ErrorIs(t, context.Cause(a.turn), line.ErrCancelled)
		require.ErrorIs(t, b.err, line.ErrCancelled)
		require.NotNil(t, c.turn)
		assert.Equal(t, []string{"c loading"}, inOrder(l))
		c.seat.Leave()
	})
}

func TestLine_NobodyOfThatName(
	t *testing.T,
) {
	l := line.New()

	require.ErrorIs(t, l.Change("a", line.Change{}), line.ErrNotInLine)
	assert.ErrorIs(t, l.Cancel("a"), line.ErrNotInLine)
}

func TestLine_Report_IsWhatTurnsSay(
	t *testing.T,
) {
	l := line.New()

	l.Join("a").Report(5, new(int64(10)))

	turn, isInLine := l.TurnOf("a")
	assert.True(t, isInLine)
	assert.Equal(t, line.Turn{State: line.Loading, Received: 5, Total: new(int64(10))}, turn)
}
