package dropping

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func switchWaiting(
	retired ...domain.Namespace,
) downloadjob.Job {
	job := switchOf(retired...)
	job.Stage, job.WaitingFor = downloadjob.StageInstalling, app
	return job
}

func TestLook_WhileASwitchWaitsForItsApp(
	t *testing.T,
) {
	both := []string{retired, "retire " + tools.String()}
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
	}{
		{"what doesn't concern it goes", func(*shelf) {}, both},
		{"what it retires stays", func(now *shelf) { now.switches[0].Retired = []domain.Namespace{tools} }, []string{retired}},
		{"what its new version needs stays", func(now *shelf) { now.target = naming(tools) }, []string{retired}},
		{"its own row stays", func(now *shelf) { now.switches[0].Namespace = tools }, []string{retired}},
		{"nothing goes when its new version isn't known", func(now *shelf) { now.target = nil }, nil},
		{"nothing is taken back", func(now *shelf) { now.needed = []domain.Namespace{library} }, both[1:]},
		{"one that can't go keeps no other", func(now *shelf) { now.refused["retire"] = assert.AnError }, both},
		{"another job is half done", func(now *shelf) { now.stage = downloadjob.StageInstalling }, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.switches, now.target = []downloadjob.Job{switchWaiting()}, &domain.Arrow{}
			tc.change(now)

			require.NoError(t, now.dropping().Look(t.Context()))

			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestLook_WhatASwitchHeldBackIsLookedAtOnceItIsRecorded(
	t *testing.T,
) {
	now := onlyLibrary()
	now.switches, now.target = []downloadjob.Job{switchWaiting(library)}, &domain.Arrow{}
	looking := now.dropping()
	require.NoError(t, looking.Look(t.Context()))
	require.Empty(t, now.calls)
	now.switches[0].Stage = downloadjob.StageDone
	looking.Rearm()

	require.NoError(t, looking.Look(t.Context()))

	assert.Equal(t, []string{retired}, now.calls)
}
