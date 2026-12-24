package jobrunner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRecovery_ADownloadContinuesAtTheFront(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a", "b")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageDownloading))

	h.start()

	h.next("fetch v1", "a")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageDownloading, "b": downloadjob.StageQueued,
	}, h.stages())
}

func TestRecovery_AnInstallIsJudgedByTheArrowsLastRun(
	t *testing.T,
) {
	interrupted := &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "interrupted", Message: "quiver stopped while the steps ran",
	}
	done := &downloadjob.Ending{Outcome: downloadjob.StageDone}
	ended := func(jobID string, outcome domainRuntime.ExecutionOutcome) *domainRuntime.ArrowRuntime {
		return &domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{JobID: jobID, Outcome: outcome}}
	}
	testCases := []struct {
		name string
		last *domainRuntime.ArrowRuntime
		want *downloadjob.Ending
	}{
		{"its own run, ended well", ended("a", domainRuntime.ExecutionOutcomeSuccess), done},
		{"its own run, ended badly", ended("a", domainRuntime.ExecutionOutcomeFailed), interrupted},
		{"the run of another job", ended("z", domainRuntime.ExecutionOutcomeSuccess), interrupted},
		{"no run", &domainRuntime.ArrowRuntime{}, interrupted},
		{"no runtime", nil, interrupted},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.core.runtimes[nsOf("a")] = tc.last
			h.enqueue("a")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, queue.Jobs[0].Ending)
		})
	}
}

func TestRecovery_WhatCannotBeReadKeepsTheRunnerFromStarting(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.readErr = assert.AnError
	h.enqueue("a")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	require.ErrorIs(t, h.runner.Start(t.Context()), assert.AnError)
	require.ErrorIs(t, jobrunner.New(unreadableQueue{}, h.core, nil, h.held).Start(t.Context()), assert.AnError)
}
