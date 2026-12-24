package downloadjob_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func finishedAt(
	id string,
	stage downloadjob.Stage,
	minute int,
) downloadjob.Job {
	return downloadjob.Job{ID: id, Stage: stage, FinishedAt: time.Date(2026, 12, 24, 1, minute, 0, 0, time.UTC)}
}

func lineOf(
	ids ...string,
) []downloadjob.Job {
	jobs := make([]downloadjob.Job, 0, len(ids))
	for _, id := range ids {
		jobs = append(jobs, downloadjob.Job{ID: id, Stage: downloadjob.StageQueued})
	}
	return jobs
}

func TestQueue_StoredAndReadAgain_IsTheSame(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		queue downloadjob.Queue
	}{
		{"empty", downloadjob.Queue{Jobs: []downloadjob.Job{}}},
		{"a line that is not in the order of its ids", downloadjob.Queue{Paused: true, Jobs: lineOf("c", "a", "b")}},
		{"the last that ended comes first", downloadjob.Queue{Jobs: append(
			lineOf("z"),
			finishedAt("a", downloadjob.StageDone, 30),
			finishedAt("c", downloadjob.StageFailed, 20),
			finishedAt("b", downloadjob.StageCancelled, 10),
			finishedAt("d", downloadjob.StageDone, 10),
		)}},
		{"a stage of a later version", downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Stage: "unpacking"}}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			stored, err := json.Marshal(tc.queue)
			require.NoError(t, err)
			var again downloadjob.Queue
			require.NoError(t, json.Unmarshal(stored, &again))

			assert.Equal(t, tc.queue, again)
		})
	}
}

func TestQueue_StoredWithAJobThatIsMissing_LeavesItOut(
	t *testing.T,
) {
	var queue downloadjob.Queue

	require.NoError(t, json.Unmarshal([]byte(`{"line":["gone","a"],"jobs":{"a":{"id":"a","stage":"queued"}}}`), &queue))

	assert.Equal(t, downloadjob.Queue{Jobs: lineOf("a")}, queue)
	require.Error(t, json.Unmarshal([]byte(`{"jobs":[]}`), &queue))
}
