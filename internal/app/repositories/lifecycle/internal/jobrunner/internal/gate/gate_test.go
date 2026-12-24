package gate

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type busy struct {
	jobs map[string]bool
	err  error
}

func (b *busy) Enter(
	_ context.Context,
	job downloadjob.Job,
) (done func(), entered bool, err error) {
	return func() {}, !b.jobs[job.ID], b.err
}

func (b *busy) IsFree(
	_ context.Context,
	job downloadjob.Job,
) (bool, error) {
	return !b.jobs[job.ID], b.err
}

func waiting(
	ids ...string,
) (queue downloadjob.Queue) {
	for _, id := range ids {
		queue.Jobs = append(queue.Jobs, downloadjob.Job{ID: id, Namespace: "github.com/acme/one@stable", Stage: downloadjob.StageQueued})
	}
	return queue
}

func TestNext_PassesOverWhoHasToWait(
	t *testing.T,
) {
	behind := waiting("a")
	behind.Jobs = append(behind.Jobs, downloadjob.Job{ID: "i", Namespace: behind.Jobs[0].Namespace, Stage: downloadjob.StageInstalling})
	testCases := []struct {
		name     string
		families busy
		queue    downloadjob.Queue
		want     string
	}{
		{"the first one", busy{}, waiting("a", "b"), "a"},
		{"the first whose family is free", busy{jobs: map[string]bool{"a": true}}, waiting("a", "b"), "b"},
		{"nobody", busy{jobs: map[string]bool{"a": true}}, waiting("a"), ""},
		{"one behind another job of its arrow", busy{}, behind, ""},
		{"one whose family is not known", busy{err: assert.AnError}, waiting("a"), "a"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			next, waits := New(&tc.families).Next(t.Context(), tc.queue)

			assert.Equal(t, tc.want, next.ID)
			assert.Equal(t, tc.want != "", waits)
		})
	}
}

func TestTakeBack_OnceItsFamilyIsFree(
	t *testing.T,
) {
	families, queue := &busy{jobs: map[string]bool{"a": true}}, waiting("a", "b")
	gate := New(families)
	_, entered, err := gate.Enter(t.Context(), queue.Jobs[0])
	require.NoError(t, err)
	require.False(t, entered)
	assert.Empty(t, gate.TakeBack(t.Context(), queue))
	families.jobs = nil
	paused := queue
	paused.Paused = true

	assert.Empty(t, gate.TakeBack(t.Context(), paused))
	assert.Equal(t, []string{"a"}, gate.TakeBack(t.Context(), queue))
	assert.Empty(t, gate.TakeBack(t.Context(), queue))

	next, _ := gate.Next(t.Context(), queue)
	assert.Equal(t, "b", next.ID)
	gate.LineUp("a")
	next, _ = gate.Next(t.Context(), queue)
	assert.Equal(t, "a", next.ID)
}

func TestForget(
	t *testing.T,
) {
	families, queue := &busy{jobs: map[string]bool{"a": true}}, waiting("a")
	gate := New(families)
	_, _, err := gate.Enter(t.Context(), queue.Jobs[0])
	require.NoError(t, err)
	families.jobs = nil

	gate.Forget(func(jobID string) bool { return jobID == "a" })

	next, _ := gate.Next(t.Context(), queue)
	assert.Equal(t, "a", next.ID)
}
