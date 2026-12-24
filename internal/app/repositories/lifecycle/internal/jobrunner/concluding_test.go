package jobrunner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type finishing struct {
	*fakeCore

	tried chan string
	errs  chan error
}

func (f *finishing) Finish(
	_ context.Context,
	job downloadjob.Job,
) error {
	f.tried <- job.ID
	return <-f.errs
}

func (f *finishing) isTried(
	h *harness,
	times int,
) {
	for range times {
		assert.Equal(h.t, "a", <-f.tried)
		h.runner.Wake()
	}
}

func finishingHarness(
	t *testing.T,
	errs ...error,
) (*harness, *finishing) {
	t.Helper()
	h := newHarness(t)
	core := &finishing{fakeCore: h.core, tried: make(chan string, 10), errs: make(chan error, 10)}
	for _, err := range errs {
		core.errs <- err
	}
	h.runner = jobrunner.New(h.queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: core}, h.held)
	h.enqueue("a")
	return h, core
}

func TestJobRunner_ConcludesOfARunThatEndedBeforeARestart(
	t *testing.T,
) {
	testCases := []struct {
		name string
		errs []error
	}{
		{"at once", []error{nil}},
		{"what it marks is gone", []error{apperrors.ErrNotFound}},
		{"tried again until it is done", []error{assert.AnError, apperrors.ErrStateViolation, nil}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h, core := finishingHarness(t, tc.errs...)
			h.core.runtimes[nsOf("a")] = succeeded("a")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			core.isTried(h, len(tc.errs))
			assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, h.reach("a", downloadjob.StageDone).Ending)
		})
	}
}

func TestJobRunner_ConcludesOfARunThatWasCarriedOut(
	t *testing.T,
) {
	h, core := finishingHarness(t, assert.AnError, nil)
	h.start()
	h.next("fetch v1", "a").end <- nil

	h.next("install", "a").end <- nil

	assert.Equal(t, "a", <-core.tried)
	h.runner.Wake()
	assert.Equal(t, "a", <-core.tried)
	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, h.reach("a", downloadjob.StageDone).Ending)
}

func TestJobRunner_AwaitOver(
	t *testing.T,
) {
	h, _ := finishingHarness(t, nil)
	h.start()
	require.NoError(t, h.runner.AwaitOver(t.Context(), "nobody"))
	h.next("fetch v1", "a").end <- nil
	install := h.next("install", "a")
	gone, leave := context.WithCancel(t.Context())
	leave()
	require.ErrorIs(t, h.runner.AwaitOver(gone, "a"), context.Canceled)

	install.end <- nil

	require.NoError(t, h.runner.AwaitOver(t.Context(), "a"))
	assert.Equal(t, downloadjob.StageDone, h.stages()["a"])
}
