package jobrunner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func newSharingHarness(
	t *testing.T,
) *harness {
	t.Helper()
	h := newHarness(t)
	library := []domain.Namespace{nsOf("library")}
	h.core.needs = map[domain.Namespace][]domain.Namespace{nsOf("a"): library, nsOf("b"): library}
	return h
}

func (h *harness) installFirst() work {
	h.t.Helper()
	h.next("fetch needed", "a").end <- nil
	h.next("fetch v1", "a").end <- nil
	return h.next("install", "a")
}

func (h *harness) installFirstAndFetchSecond() work {
	h.t.Helper()
	h.next("fetch needed", "a").end <- nil
	h.next("fetch v1", "a").end <- nil
	both := h.nextTwo()
	require.Contains(h.t, both, "install a")
	require.Contains(h.t, both, "fetch v1 b")
	both["fetch v1 b"].end <- nil
	return both["install a"]
}

func TestShared_WhatAJobStillHasToInstall_IsLeftToIt(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ends func(h *harness, first work)
	}{
		{"it is installed", func(h *harness, _ work) { h.core.ended <- domainRuntime.ArrowRuntime{} }},
		{"its job failed", func(_ *harness, first work) { first.end <- assert.AnError }},
		{"its job was abandoned", func(h *harness, _ work) { h.runner.Abandon(nsOf("a")) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSharingHarness(t)
			h.enqueue("a", "b")
			h.start()
			first := h.installFirstAndFetchSecond()

			require.Equal(t, nsOf("library"), <-h.core.listened)
			assert.Empty(t, h.core.works, "its steps wait")
			tc.ends(h, first)
			h.next("install", "b").end <- nil
			h.reach("b", downloadjob.StageDone)
		})
	}
}

func TestShared_WhatWasInstalledMeanwhile_IsNotWaitedFor(
	t *testing.T,
) {
	h := newSharingHarness(t)
	h.core.runtimes[nsOf("library")] = &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}
	h.enqueue("a", "b")
	h.start()
	h.installFirstAndFetchSecond()

	h.next("install", "b")
}

func TestShared_WhatCannotBeFollowed_FailsTheJob(
	t *testing.T,
) {
	testCases := []struct {
		name string
		hurt func(core *fakeCore)
	}{
		{"its end", func(core *fakeCore) { core.lisErr = assert.AnError }},
		{"its state", func(core *fakeCore) { core.readErr = assert.AnError }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSharingHarness(t)
			tc.hurt(h.core)
			h.enqueue("a", "b")
			h.start()
			h.installFirstAndFetchSecond()

			assert.Equal(t, "internal", h.reach("b", downloadjob.StageFailed).Ending.Code)
		})
	}
}

func TestShared_AJobThatIsStopped_WaitsForNobody(
	t *testing.T,
) {
	h := newSharingHarness(t)
	h.enqueue("a", "b")
	h.start()
	h.installFirstAndFetchSecond()
	<-h.core.listened

	require.NoError(t, h.runner.Stop(t.Context()))

	assert.Equal(t, downloadjob.StageInstalling, h.stages()["b"])
}

func TestShared_NothingOfItsOwnToFetch_ShowsNothingToFetch(
	t *testing.T,
) {
	h := newSharingHarness(t)
	h.core.sizes[nsOf("b")] = downloadjob.Size{Total: new(int64)}
	h.enqueue("a")
	h.start()
	h.installFirst()

	h.enqueue("b")

	job := h.reach("b", downloadjob.StageInstalling)
	assert.Zero(t, job.Files)
}
