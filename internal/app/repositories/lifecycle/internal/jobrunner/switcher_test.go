package jobrunner_test

import (
	"context"
	"log/slog"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func interruptedSwitch(
	t *testing.T,
) *harness {
	t.Helper()
	h := newHarness(t)
	h.interruptSwitch("a")
	return h
}

func (h *harness) interruptSwitch(
	id string,
) {
	h.t.Helper()
	h.enqueueSwitch(id)
	require.NoError(h.t, h.queue.Advance(h.t.Context(), id, downloadjob.StageInstalling))
}

func TestSwitch_CutOff_GoesOnOnlyWhenCoreIsReady(
	t *testing.T,
) {
	tests := []struct {
		name     string
		runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
		want     downloadjob.Stage
		recorded []string
		restored []domain.Namespace
	}{
		{
			name:     "its steps ended well, nothing was moved",
			runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{nsOf("a"): succeeded("a")},
			want:     downloadjob.StageDone, recorded: []string{"a"},
		},
		{
			name:     "its steps ended well, the state was moved",
			runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{nextOf("a"): succeeded("a")},
			want:     downloadjob.StageDone, recorded: []string{"a"},
		},
		{name: "its steps were cut off", want: downloadjob.StageFailed, restored: []domain.Namespace{nsOf("a")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := interruptedSwitch(t)
			h.core.runtimes = tt.runtimes

			h.start()
			assert.Equal(t, []string{"a"}, h.switches.held)
			assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())

			h.runner.GoOn()
			h.reach("a", tt.want)
			assert.Equal(t, tt.recorded, h.core.recorded)
			assert.Equal(t, tt.restored, h.core.restored)
		})
	}
}

func TestSwitch_TheQueueIsReadOnlyLater_StillGoesOn(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.switches.holdErr = assert.AnError
	h.queue.unreadable.Store(true)
	h.start()
	<-h.queue.refused
	h.runner.GoOn()
	h.queue.heal()
	h.runner.Wake()

	job := h.reach("a", downloadjob.StageFailed)

	assert.Equal(t, "interrupted", job.Ending.Code)
}

func TestSwitch_AMoveThatFails_IsTriedAgain(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueueSwitch("a")
	h.start()
	h.next("fetch v2", "a").end <- nil
	steps := h.next("install", "a")
	h.core.mu.Lock()
	h.core.runtimes[nsOf("a")] = succeeded("a")
	h.core.recErr = apperrors.ErrStateViolation
	h.core.mu.Unlock()

	steps.end <- apperrors.ErrStateViolation
	tryAgain := <-h.pauses
	h.core.heal()
	tryAgain()

	h.reach("a", downloadjob.StageDone)
}

func TestSwitch_ARuntimeThatCannotBeRead_EndsNothing(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueueSwitch("a")
	h.start()
	h.next("fetch v2", "a").end <- nil
	steps := h.next("install", "a")
	h.core.mu.Lock()
	h.core.runtimes[nsOf("a")] = succeeded("a")
	h.core.readErr = assert.AnError
	h.core.mu.Unlock()

	steps.end <- assert.AnError
	tryAgain := <-h.pauses
	h.core.heal()
	tryAgain()

	h.reach("a", downloadjob.StageDone)
	assert.Equal(t, []string{"a"}, h.core.recorded)
}

func TestSwitch_StepsThatFailed_FailTheJob(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueueSwitch("a")
	h.start()
	h.next("fetch v2", "a").end <- nil

	h.next("install", "a").end <- apperrors.ErrArrowRunning

	assert.Equal(t, "arrow_running", h.reach("a", downloadjob.StageFailed).Ending.Code)
}

func TestSwitch_AReleaseThatMoved_IsPlannedWithWhatGoesThen(
	t *testing.T,
) {
	redis := []domain.Namespace{"github.com/acme/redis@v7"}
	h := newHarness(t)
	h.switches.retired = redis
	h.core.verdicts = []verdict{{target: domain.Available{Ref: "v2", Commit: "c3"}, moved: true}}
	h.enqueueSwitch("a")
	h.start()

	h.next("fetch v2", "a").end <- nil

	job := h.await(func(queue downloadjob.Queue) bool {
		job, _ := queue.Find("a")
		return job.Target.Commit == "c3"
	}, "a")
	assert.Equal(t, redis, job.Retired)
}

func switchesThatWaitForTheirApp() map[string]func(
	h *harness,
) {
	return map[string]func(
		h *harness,
	){
		"after its steps": func(h *harness) {
			h.core.open = make(chan struct{})
			h.enqueueSwitch("a")
			h.start()
			h.next("fetch v2", "a").end <- nil
			h.next("install", "a").end <- nil
		},
		"after a restart": func(h *harness) {
			h.interruptSwitch("a")
			h.core.open = make(chan struct{})
			h.core.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{nsOf("a"): succeeded("a")}
			h.start()
			h.runner.GoOn()
		},
	}
}

func TestSwitch_ThatWaitsForAnOpenApp_HoldsNobodyElseUp(
	t *testing.T,
) {
	for name, begin := range switchesThatWaitForTheirApp() {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			begin(h)
			require.Equal(t, "a", <-h.core.waits)
			h.enqueue("b")
			h.next("fetch v1", "b").end <- nil
			h.next("install", "b").end <- nil
			h.reach("b", downloadjob.StageDone)
			assert.Equal(t, downloadjob.StageInstalling, h.stages()["a"])

			close(h.core.open)

			assert.True(t, h.reach("a", downloadjob.StageDone).Stepped)
		})
	}
}

type errorCount struct {
	slog.Handler

	count atomic.Int64
}

func (e *errorCount) Enabled(
	_ context.Context,
	level slog.Level,
) bool {
	return level >= slog.LevelError
}

func (e *errorCount) Handle(
	context.Context,
	slog.Record,
) error {
	e.count.Add(1)
	return nil
}

func countErrors(
	t *testing.T,
) *errorCount {
	t.Helper()
	before, errs := slog.Default(), &errorCount{Handler: slog.DiscardHandler}
	slog.SetDefault(slog.New(errs))
	t.Cleanup(func() { slog.SetDefault(before) })
	return errs
}

func TestSwitch_GoesOnAfterARestart_UntilTheRunnerStops(
	t *testing.T,
) {
	recorded := func(h *harness) []string { return h.core.recorded }
	restored := func(h *harness) []string {
		return slices.Repeat([]string{"a"}, len(h.core.restoredOnes()))
	}
	tests := map[string]struct {
		runtime *domainRuntime.ArrowRuntime
		did     func(
			h *harness,
		) []string
		want downloadjob.Stage
	}{
		"its app is open":         {succeeded("a"), recorded, downloadjob.StageDone},
		"what it did is put back": {nil, restored, downloadjob.StageFailed},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			errs := countErrors(t)
			h := interruptedSwitch(t)
			h.core.open = make(chan struct{})
			h.runSince(tt.runtime)
			h.start()
			h.runner.GoOn()
			<-h.core.waits
			h.enqueue("b")
			h.next("fetch v1", "b").end <- nil
			h.next("install", "b").end <- nil
			h.reach("b", downloadjob.StageDone)

			close(h.core.open)

			h.reach("a", tt.want)
			assert.Equal(t, []string{"a"}, tt.did(h))
			assert.Zero(t, errs.count.Load())
		})
	}
}

func TestSwitch_ThatNobodyCanRead_IsPutBackBesideTheLoop(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.core.open = make(chan struct{})
	h.core.readErr = apperrors.ErrStateUnreadable
	h.start()
	h.runner.GoOn()
	<-h.core.waits
	h.core.heal()
	h.enqueue("b")
	h.next("fetch v1", "b").end <- nil
	h.next("install", "b").end <- nil
	h.reach("b", downloadjob.StageDone)

	close(h.core.open)

	assert.Equal(t, "state_unreadable", h.reach("a", downloadjob.StageFailed).Ending.Code)
	assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restoredOnes())
}

func TestSwitch_CoreStopsWhileTheAppIsOpen_IsNoError(
	t *testing.T,
) {
	errs := countErrors(t)
	h := interruptedSwitch(t)
	h.core.open = make(chan struct{})
	h.runSince(succeeded("a"))
	h.start()
	h.runner.GoOn()
	<-h.core.waits

	require.NoError(t, h.runner.Stop(context.Background()))

	assert.Zero(t, errs.count.Load())
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
}

func TestSwitch_TheAppRanSinceItsStepsEnded_StillGoesForward(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.core.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{nsOf("a"): succeeded("a")}
	h.start()
	h.await(func(queue downloadjob.Queue) bool { return queue.Jobs[0].Stepped }, "a")
	h.core.mu.Lock()
	h.core.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{nsOf("a"): succeeded("the app")}
	h.core.mu.Unlock()

	h.runner.GoOn()

	h.reach("a", downloadjob.StageDone)
	assert.Empty(t, h.core.restored)
}

func (h *harness) runSince(
	runtime *domainRuntime.ArrowRuntime,
) {
	h.core.mu.Lock()
	defer h.core.mu.Unlock()
	h.core.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{nsOf("a"): runtime}
}

func TestSwitch_ThatItsStepsEndedIsWrittenLate_TheAppRanMeanwhile(
	t *testing.T,
) {
	tests := map[string]func(
		t *testing.T,
	) *harness{
		"an error came after the steps": func(t *testing.T) *harness {
			h := newHarness(t)
			h.enqueueSwitch("a")
			h.start()
			h.next("fetch v2", "a").end <- nil
			steps := h.next("install", "a")
			h.runSince(succeeded("a"))
			h.queue.unwritable.Store(true)
			steps.end <- assert.AnError
			return h
		},
		"all went well": func(t *testing.T) *harness {
			h := newHarness(t)
			h.enqueueSwitch("a")
			h.start()
			h.next("fetch v2", "a").end <- nil
			steps := h.next("install", "a")
			h.runSince(succeeded("a"))
			h.queue.unwritable.Store(true)
			steps.end <- nil
			return h
		},
		"at a start": func(t *testing.T) *harness {
			h := interruptedSwitch(t)
			h.runSince(succeeded("a"))
			h.queue.unwritable.Store(true)
			h.start()
			return h
		},
	}
	for name, begin := range tests {
		t.Run(name, func(t *testing.T) {
			h := begin(t)
			require.Equal(t, "steps a", <-h.queue.refused)
			h.runSince(succeeded("the app"))
			h.queue.heal()
			h.endPauses()

			h.runner.GoOn()
			h.runner.Wake()

			assert.True(t, h.reach("a", downloadjob.StageDone).Stepped)
			assert.Equal(t, []string{"a"}, h.core.recorded)
			assert.Empty(t, h.core.restored)
		})
	}
}

func TestSwitch_HowItsStepsEndedIsReadLate_StillGoesForward(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.runSince(succeeded("a"))
	h.core.readErr = assert.AnError
	h.start()
	h.runner.GoOn()
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())

	h.core.heal()
	h.endPauses()

	assert.True(t, h.reach("a", downloadjob.StageDone).Stepped)
	assert.Empty(t, h.core.restored)
}

func TestSwitch_AStepThatStillLives_KeepsItUntilItHasEnded(
	t *testing.T,
) {
	tests := map[string]struct {
		after *domainRuntime.ArrowRuntime
		want  downloadjob.Stage
	}{
		"it ended well":  {succeeded("a"), downloadjob.StageDone},
		"it was cut off": {&domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, downloadjob.StageFailed},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := interruptedSwitch(t)
			h.core.becomes(nsOf("a"), stillUpdatingFor("a"))
			h.start()
			h.runner.GoOn()
			h.enqueue("b")
			h.next("fetch v1", "b")
			assert.Equal(t, downloadjob.StageInstalling, h.stages()["a"])
			assert.Empty(t, h.core.restoredOnes())

			h.core.becomes(nsOf("a"), tc.after)
			h.runner.Wake()

			assert.Equal(t, tc.want, h.reach("a", tc.want).Stage)
		})
	}
}

func TestSwitch_AStateNobodyCanRead_EndsItAndPutsItBack(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.core.readErr = apperrors.ErrStateUnreadable
	h.core.listErr = apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{nsOf("a")})

	h.start()
	h.runner.GoOn()

	assert.Equal(t, apperrors.CodeStateUnreadable, h.reach("a", downloadjob.StageFailed).Ending.Code)
	assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restoredOnes())
}

func TestSwitch_ThatCannotBeUndoneYet_IsTriedAtGrowingPauses(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.core.restErr = assert.AnError
	h.start()
	h.runner.GoOn()

	for _, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second} {
		assert.Equal(t, want, <-h.lasting)
		(<-h.pauses)()
	}
}
