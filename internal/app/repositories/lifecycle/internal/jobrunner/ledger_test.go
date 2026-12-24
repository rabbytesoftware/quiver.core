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
		book := newLedger(nil, func() { wakes <- struct{}{} })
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
		book := newLedger(nil, func() { wakes <- struct{}{} })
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

func TestLedger_AWriteThatFailsWhileAnotherIsTriedAgain_IsKept(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		book := newLedger(nil, func() {})
		defer book.close()
		ending := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		stage := &writes{began: time.Now(), fails: 1, reason: assert.AnError}
		beginSteps := func(ctx context.Context) error {
			if err := stage.entry(ctx); err != nil {
				return err
			}
			book.write(ctx, "a", ending.entry)
			return nil
		}
		book.write(t.Context(), "a", beginSteps)

		book.hurry()
		book.retry(t.Context())
		assert.True(t, book.holds("a"), "the ending is still to be written")

		book.hurry()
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

func checkRefusal(
	t *testing.T,
	reason error,
) {
	book := newLedger(nil, func() { t.Error("woken for a write that was refused") })
	refused := &writes{began: time.Now(), fails: 1, reason: reason}

	book.write(t.Context(), "a", refused.entry)
	book.hurry()
	book.retry(t.Context())

	assert.False(t, book.holds("a"))
	assert.Len(t, refused.at, 1)
}

func TestLedger_AnEntryHasItsOwnTime(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		book := newLedger(nil, func() {})
		defer book.close()
		full := &writes{began: time.Now(), fails: 9, reason: assert.AnError}
		book.write(t.Context(), "a", full.entry)

		for range 5 {
			book.retry(t.Context())
		}
		assert.Len(t, full.at, 1)

		book.hurry()
		book.retry(t.Context())
		assert.Len(t, full.at, 2)
	})
}
