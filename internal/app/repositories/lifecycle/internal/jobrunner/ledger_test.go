package jobrunner

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

type pause struct {
	ends time.Duration
	then func()
}

type clock struct {
	now    time.Duration
	pauses []pause
	woken  int
}

func (c *clock) after(
	length time.Duration,
	then func(),
) {
	c.pauses = append(c.pauses, pause{ends: c.now + length, then: then})
	slices.SortStableFunc(c.pauses, func(
		one pause,
		other pause,
	) int {
		return cmp.Compare(one.ends, other.ends)
	})
}

func (c *clock) wake() {
	c.woken++
}

func (c *clock) endNext() {
	next := c.pauses[0]
	c.pauses = c.pauses[1:]
	c.now = next.ends
	next.then()
}

func (c *clock) newLedger() *ledger {
	return newLedger(nil, c.wake, c.after)
}

func (c *clock) keepTrying(
	ctx context.Context,
	book *ledger,
	jobID string,
) {
	for book.holds(jobID) {
		c.endNext()
		book.retry(ctx)
	}
}

func (c *clock) failing(
	fails int,
	reason error,
) *writes {
	return &writes{clock: c, fails: fails, reason: reason}
}

type writes struct {
	clock  *clock
	fails  int
	reason error
	at     []time.Duration
}

func (w *writes) entry(
	context.Context,
) error {
	w.at = append(w.at, w.clock.now)
	if len(w.at) <= w.fails {
		return w.reason
	}
	return nil
}

func TestLedger_WaitsLongerAfterEachWriteThatFailed(
	t *testing.T,
) {
	c := &clock{}
	book, full := c.newLedger(), c.failing(9, assert.AnError)

	book.write(t.Context(), "a", full.entry)
	c.keepTrying(t.Context(), book, "a")

	assert.Equal(t, []time.Duration{
		0, 1 * time.Second, 3 * time.Second, 7 * time.Second, 15 * time.Second, 31 * time.Second,
		63 * time.Second, 123 * time.Second, 183 * time.Second, 243 * time.Second,
	}, full.at)
	assert.Equal(t, 9, c.woken)
}

func TestLedger_StartsOverWhenNothingIsLeft(
	t *testing.T,
) {
	c := &clock{}
	book, first, second := c.newLedger(), c.failing(3, assert.AnError), c.failing(1, assert.AnError)
	book.write(t.Context(), "a", first.entry)
	c.keepTrying(t.Context(), book, "a")
	book.settled()
	began := c.now

	book.write(t.Context(), "b", second.entry)
	c.keepTrying(t.Context(), book, "b")

	assert.Equal(t, []time.Duration{began, began + time.Second}, second.at)
}

func TestLedger_AnUnrelatedWake_LeavesAnEntryItsOwnTime(
	t *testing.T,
) {
	c := &clock{}
	book, first, second, waiting := c.newLedger(), c.failing(2, assert.AnError), c.failing(1, assert.AnError), c.failing(0, nil)
	book.write(t.Context(), "a", first.entry)
	book.retry(t.Context())
	c.endNext()
	book.retry(t.Context())
	book.write(t.Context(), "b", second.entry)
	book.await("c", waiting.entry)

	c.keepTrying(t.Context(), book, "a")

	assert.Equal(t, []time.Duration{0, 1 * time.Second, 3 * time.Second}, first.at)
	assert.Equal(t, []time.Duration{1 * time.Second, 2 * time.Second}, second.at)
	assert.Equal(t, []time.Duration{2 * time.Second}, waiting.at, "what waits for a step is asked at each wake")
}

func TestLedger_APauseThatLostItsEntry_EndsOnceAndBeginsNoOther(
	t *testing.T,
) {
	succeed := func(context.Context) error { return nil }
	tests := map[string]struct {
		meanwhile func(book *ledger)
		wakes     int
	}{
		"another write went through": {func(book *ledger) { book.write(t.Context(), "a", succeed) }, 0},
		"its entry was taken away":   {func(book *ledger) { delete(book.open, "a") }, 1},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) { checkLostPause(t, tc.meanwhile, tc.wakes) })
	}
}

func checkLostPause(
	t *testing.T,
	meanwhile func(book *ledger),
	want int,
) {
	t.Helper()
	c := &clock{}
	book := c.newLedger()
	book.write(t.Context(), "a", func(context.Context) error { return assert.AnError })
	meanwhile(book)

	c.endNext()
	book.retry(t.Context())

	assert.Equal(t, want, c.woken)
	assert.Empty(t, c.pauses)
	assert.Empty(t, book.paused)
}

func TestLedger_AFailedQueue_IsTriedOnceForEachPause(
	t *testing.T,
) {
	c := &clock{}
	book, woken := c.newLedger(), []time.Duration{}

	for range 3 {
		book.later()
		c.endNext()
		woken = append(woken, c.now)
		book.retry(t.Context())
	}
	book.settled()

	assert.Equal(t, []time.Duration{1 * time.Second, 3 * time.Second, 7 * time.Second}, woken)
	assert.Equal(t, 3, c.woken)
	assert.Empty(t, c.pauses)
}

func TestLedger_AWriteThatFailsWhileAnotherIsTriedAgain_IsKept(
	t *testing.T,
) {
	c := &clock{}
	book, ending, stage := c.newLedger(), c.failing(1, assert.AnError), c.failing(1, assert.AnError)
	book.write(t.Context(), "a", stage.followedBy(book, ending))

	c.endNext()
	book.retry(t.Context())
	assert.True(t, book.holds("a"), "the ending is still to be written")

	c.endNext()
	book.retry(t.Context())
	assert.False(t, book.holds("a"))
	assert.Equal(t, []int{2, 2}, []int{len(stage.at), len(ending.at)})
}

func TestLedger_ARefusalIsNotTriedAgain(
	t *testing.T,
) {
	reasons := []error{
		apperrors.ErrDownloadNotFound, apperrors.ErrDownloadFinished,
		apperrors.ErrDownloadAlreadyInstalling, apperrors.ErrStateViolation,
	}
	for _, reason := range reasons {
		t.Run(reason.Error(), func(t *testing.T) { checkRefusal(t, reason) })
	}
}

func (w *writes) followedBy(
	book *ledger,
	next *writes,
) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := w.entry(ctx); err != nil {
			return err
		}
		book.write(ctx, "a", next.entry)
		return nil
	}
}

func checkRefusal(
	t *testing.T,
	reason error,
) {
	c := &clock{}
	book, refused := c.newLedger(), c.failing(1, reason)

	book.write(t.Context(), "a", refused.entry)
	book.retry(t.Context())

	assert.False(t, book.holds("a"))
	assert.Len(t, refused.at, 1)
	assert.Empty(t, c.pauses)
	assert.Zero(t, c.woken)
}

func TestLedger_APauseThatEndsAfterItClosed_WakesNobody(
	t *testing.T,
) {
	c := &clock{}
	book := c.newLedger()
	book.write(t.Context(), "a", c.failing(1, assert.AnError).entry)

	book.close()
	c.endNext()

	assert.Zero(t, c.woken)
}
