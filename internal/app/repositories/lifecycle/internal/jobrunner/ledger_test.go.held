package jobrunner

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/gate"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
<<<<<<< HEAD
	c := &clock{}
	book, first, second, waiting := c.newLedger(), c.failing(2, assert.AnError), c.failing(1, assert.AnError), c.failing(0, nil)
	book.write(t.Context(), "a", first.entry)
	book.retry(t.Context())
	c.endNext()
	book.retry(t.Context())
	book.write(t.Context(), "b", second.entry)
	book.await("c", waiting.entry)
=======
	synctest.Test(t, func(t *testing.T) {
		wakes := make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} })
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
		book.call()
>>>>>>> 0bde1c23

	c.keepTrying(t.Context(), book, "a")

<<<<<<< HEAD
	assert.Equal(t, []time.Duration{0, 1 * time.Second, 3 * time.Second}, first.at)
	assert.Equal(t, []time.Duration{1 * time.Second, 2 * time.Second}, second.at)
	assert.Equal(t, []time.Duration{2 * time.Second}, waiting.at, "what waits for a step is asked at each wake")
=======
		assert.Equal(t, []time.Duration{0, 1 * time.Second, 3 * time.Second}, first.at)
		assert.Equal(t, []time.Duration{1 * time.Second, 2 * time.Second}, second.at)
		assert.Equal(t, []time.Duration{2 * time.Second}, waiting.at, "what waits for a step is asked when somebody calls")
	})
>>>>>>> 0bde1c23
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
	book.call()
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

func TestLedger_AnEntryHasItsOwnTime(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		wakes := make(chan struct{}, 1)
		book := newLedger(nil, func() { wakes <- struct{}{} })
		defer book.close()
		full := &writes{began: time.Now(), fails: 9, reason: assert.AnError}
		book.write(t.Context(), "a", full.entry)

		for range 5 {
			book.call()
			book.retry(t.Context())
		}
		assert.Len(t, full.at, 1)

		<-wakes
		book.retry(t.Context())
		assert.Len(t, full.at, 2)
	})
}

type unusedQueue = Queue

type leftStep struct {
	Runtime
	unusedQueue

	asked    int
	unread   error
	isOver   bool
	finished []downloadjob.Ending
}

func (s *leftStep) GetRuntime(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return nil, nil
}

func (s *leftStep) Finish(
	_ context.Context,
	_ string,
	ending downloadjob.Ending,
) error {
	s.finished = append(s.finished, ending)
	return nil
}

func (s *leftStep) lives(
	context.Context,
	downloadjob.Job,
) (bool, error) {
	s.asked++
	return !s.isOver, s.unread
}

type extendingRows struct{}

func (extendingRows) Get(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return &domain.Arrow{Extends: &domain.Extends{Arrow: "github.com/acme/server"}}, nil
}

func (extendingRows) ParentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return "github.com/acme/server@v1", true, nil
}

func TestLedger_AStepThatLives_IsAskedAboutOnceForEachCall(
	t *testing.T,
) {
	const longEnoughToSpin = 20
	step, crew := &leftStep{}, newCrew()
	book := newLedger(step, crew.wake)
	defer book.close()
	turns := parentturn.New(extendingRows{}, extendingRows{})
	turns.OnFree(crew.wake)
	left := newRecovery(book, step, step, nil, nil, gate.New(turns), nil, step.lives)
	maps := downloadjob.Job{ID: "maps", Namespace: "github.com/acme/maps@v1", Stage: downloadjob.StageInstalling}
	skins := downloadjob.Job{ID: "skins", Namespace: "github.com/acme/skins@v1"}
	workOff := func() {
		for woken := 0; len(crew.signal) > 0 && woken < longEnoughToSpin; woken++ {
			<-crew.signal
			book.retry(t.Context())
			left.goOn(t.Context())
		}
	}
	call := func() {
		book.call()
		crew.wake()
		workOff()
	}

	left.write(t.Context(), maps, left.concludeInTurn)
	workOff()
	assert.Equal(t, 1, step.asked)
	call()
	assert.Equal(t, 2, step.asked)
	crew.wake()
	workOff()
	assert.Equal(t, 2, step.asked, "nobody called")
	free, err := turns.IsFree(t.Context(), skins)
	require.NoError(t, err)
	assert.False(t, free, "its family waits for the step")

	step.isOver = true
	call()

	assert.Equal(t, 3, step.asked)
	assert.Equal(t, []downloadjob.Ending{failureOf(apperrors.ErrInterrupted)}, step.finished)
	free, err = turns.IsFree(t.Context(), skins)
	require.NoError(t, err)
	assert.True(t, free)
}

func TestLedger_AStepNobodyCouldAskAbout_KeepsTheTurnOfItsFamily(
	t *testing.T,
) {
	for name, unread := range map[string]error{"tried again": assert.AnError, "refused": apperrors.ErrStateViolation} {
		t.Run(name, func(t *testing.T) { checkTurnAfter(t, unread) })
	}
}

func checkTurnAfter(
	t *testing.T,
	unread error,
) {
	t.Helper()
	step := &leftStep{unread: unread}
	book, turns := newLedger(step, func() {}), parentturn.New(extendingRows{}, extendingRows{})
	defer book.close()
	left := newRecovery(book, step, step, nil, nil, gate.New(turns), nil, step.lives)

	left.write(t.Context(), downloadjob.Job{ID: "maps", Namespace: "github.com/acme/maps@v1"}, left.concludeInTurn)

	free, err := turns.IsFree(t.Context(), downloadjob.Job{ID: "skins", Namespace: "github.com/acme/skins@v1"})
	require.NoError(t, err)
	assert.Equal(t, book.holds("maps"), !free)
	assert.Equal(t, isRefusal(unread), free)
}

func (s *leftStep) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return downloadjob.Queue{Jobs: []downloadjob.Job{
		{ID: "maps", Namespace: "github.com/acme/maps@v1", Verb: downloadjob.VerbInstall, Stage: downloadjob.StageInstalling},
	}}, nil
}

type nothingHeld struct {
	Holding
}

func (nothingHeld) Sweep(
	downloadjob.Queue,
) error {
	return nil
}

func (nothingHeld) Unrestored() []domain.Namespace {
	return nil
}

type idlePerformer struct {
	Performer
}

type lateWrite struct {
	reason     error
	hasSettled bool
}

func (w *lateWrite) settle(
	context.Context,
) (hasSettled bool, err error) {
	return w.hasSettled, w.reason
}

func TestJobRunner_ARowThatIsWrittenLater_CountsAsACall(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		calls int
		asked []int
	}{
		{"its first write after a start failed", 0, []int{1, 1, 1, 2}},
		{"the call for its late end came before it was written", 1, []int{1, 2, 2, 3}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkLateWrite(t, tc.calls, tc.asked) })
	}
}

func checkLateWrite(
	t *testing.T,
	calls int,
	want []int,
) {
	t.Helper()
	step, row := &leftStep{}, &lateWrite{reason: assert.AnError}
	turns := parentturn.New(extendingRows{}, extendingRows{})
	performers := map[downloadjob.Verb]Performer{downloadjob.VerbInstall: idlePerformer{}}
	runner := New(step, step, performers, nothingHeld{}, turns, step.lives, row.settle).(*jobRunner)
	defer runner.ledger.close()
	queue, err := step.Queue(t.Context())
	require.NoError(t, err)

	runner.recovery.recover(t.Context(), queue)
	asked := []int{step.asked}
	for range calls {
		runner.Wake()
	}
	for range 2 {
		runner.goOn(t.Context())
		asked = append(asked, step.asked)
	}
	step.isOver, *row = true, lateWrite{hasSettled: true}
	runner.goOn(t.Context())

	assert.Equal(t, want, append(asked, step.asked))
	assert.Equal(t, []downloadjob.Ending{failureOf(apperrors.ErrInterrupted)}, step.finished)
}

func TestJobRunner_AManifestThatIsPutBackLater_BringsAnotherLook(
	t *testing.T,
) {
	step, row := &leftStep{}, &lateWrite{}
	turns := parentturn.New(extendingRows{}, extendingRows{})
	performers := map[downloadjob.Verb]Performer{downloadjob.VerbUpdate: idlePerformer{}}
	runner := New(step, step, performers, nothingHeld{}, turns, step.lives, row.settle).(*jobRunner)
	defer runner.ledger.close()
	runner.recovery.done = true
	runner.recovery.unrestored = []domain.Namespace{"github.com/acme/app@v1"}

	runner.goOn(t.Context())
	assert.Len(t, runner.crew.signal, 1)
	<-runner.crew.signal
	runner.goOn(t.Context())

	assert.Empty(t, runner.crew.signal)
	assert.Empty(t, runner.recovery.unrestored)
}
