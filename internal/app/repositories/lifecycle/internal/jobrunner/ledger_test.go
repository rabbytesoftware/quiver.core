package jobrunner

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

type writes struct {
	began  time.Time
	fails  int
	reason error
	at     []time.Duration
}

func (w *writes) entry(
	context.Context,
) error {
	w.at = append(w.at, time.Since(w.began))
	if len(w.at) <= w.fails {
		return w.reason
	}
	return nil
}

func afterwards(
	pause time.Duration,
	then func(),
) {
	time.AfterFunc(pause, then)
}

func keepTrying(
	ctx context.Context,
	book *ledger,
	wakes <-chan struct{},
	jobID string,
) {
	for book.holds(jobID) {
		<-wakes
		book.retry(ctx)
	}
}

func TestLedger_WaitsLongerAfterEachWriteThatFailed(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		wakes := make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} }, afterwards)
		defer book.close()
		full := &writes{began: time.Now(), fails: 9, reason: assert.AnError}

		book.write(t.Context(), "a", full.entry)
		keepTrying(t.Context(), book, wakes, "a")

		assert.Equal(t, []time.Duration{
			0, 1 * time.Second, 3 * time.Second, 7 * time.Second, 15 * time.Second, 31 * time.Second,
			63 * time.Second, 123 * time.Second, 183 * time.Second, 243 * time.Second,
		}, full.at)
	})
}

func TestLedger_StartsOverWhenNothingIsLeft(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		wakes := make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} }, afterwards)
		defer book.close()
		first := &writes{began: time.Now(), fails: 3, reason: assert.AnError}
		book.write(t.Context(), "a", first.entry)
		keepTrying(t.Context(), book, wakes, "a")
		book.settled()

		second := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		book.write(t.Context(), "b", second.entry)
		keepTrying(t.Context(), book, wakes, "b")

		assert.Equal(t, []time.Duration{0, time.Second}, second.at)
	})
}

func TestLedger_AnUnrelatedWake_LeavesAnEntryItsOwnTime(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		wakes := make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} }, afterwards)
		defer book.close()
		first := &writes{began: time.Now(), fails: 2, reason: assert.AnError}
		second := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		waiting := &writes{began: time.Now()}
		book.write(t.Context(), "a", first.entry)
		book.retry(t.Context())
		<-wakes
		book.retry(t.Context())
		book.write(t.Context(), "b", second.entry)
		book.await("c", waiting.entry)

		keepTrying(t.Context(), book, wakes, "a")

		assert.Equal(t, []time.Duration{0, 1 * time.Second, 3 * time.Second}, first.at)
		assert.Equal(t, []time.Duration{1 * time.Second, 2 * time.Second}, second.at)
		assert.Equal(t, []time.Duration{2 * time.Second}, waiting.at, "what waits for a step is asked at each wake")
	})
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
	wakes, pauses := 0, []func(){}
	book := newLedger(nil, func() { wakes++ }, func(_ time.Duration, then func()) { pauses = append(pauses, then) })
	book.write(t.Context(), "a", func(context.Context) error { return assert.AnError })
	meanwhile(book)

	pauses[0]()
	book.retry(t.Context())

	assert.Equal(t, want, wakes)
	assert.Len(t, pauses, 1)
	assert.Empty(t, book.paused)
}

func TestLedger_AFailedQueue_IsTriedOnceForEachPause(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		began, wakes := time.Now(), make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} }, afterwards)
		defer book.close()
		woken := []time.Duration{}

		for range 3 {
			book.later()
			<-wakes
			woken = append(woken, time.Since(began))
			book.retry(t.Context())
		}
		book.settled()
		synctest.Wait()

		assert.Equal(t, []time.Duration{1 * time.Second, 3 * time.Second, 7 * time.Second}, woken)
		assert.Empty(t, wakes)
	})
}

func TestLedger_AWriteThatFailsWhileAnotherIsTriedAgain_IsKept(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		wakes := make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} }, afterwards)
		defer book.close()
		ending := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		stage := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		book.write(t.Context(), "a", stage.followedBy(book, ending))

		<-wakes
		book.retry(t.Context())
		assert.True(t, book.holds("a"), "the ending is still to be written")

		<-wakes
		book.retry(t.Context())
		assert.False(t, book.holds("a"))
		assert.Equal(t, []int{2, 2}, []int{len(stage.at), len(ending.at)})
	})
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
	book := newLedger(nil, func() { t.Error("woken for a write that was refused") }, afterwards)
	refused := &writes{began: time.Now(), fails: 1, reason: reason}

	book.write(t.Context(), "a", refused.entry)
	book.retry(t.Context())

	assert.False(t, book.holds("a"))
	assert.Len(t, refused.at, 1)
}

func TestLedger_APauseThatEndsAfterItClosed_WakesNobody(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		woken := 0
		book := newLedger(nil, func() { woken++ }, afterwards)
		full := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		book.write(t.Context(), "a", full.entry)

		book.close()
		time.Sleep(longestPause)
		synctest.Wait()

		assert.Zero(t, woken)
	})
}
