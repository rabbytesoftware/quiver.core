package downloadjob_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func mixedQueue() downloadjob.Queue {
	return downloadjob.Queue{Jobs: []downloadjob.Job{
		{ID: "installing", Namespace: "github.com/acme/app@stable", Stage: downloadjob.StageInstalling},
		{ID: "downloading", Namespace: "github.com/acme/site@stable", Stage: downloadjob.StageDownloading},
		{ID: "queued", Namespace: "github.com/acme/shop@stable", Stage: downloadjob.StageQueued},
		{ID: "done", Namespace: "github.com/acme/tool@stable", Stage: downloadjob.StageDone},
		{ID: "failed", Namespace: "github.com/acme/shop@stable", Stage: downloadjob.StageFailed},
	}}
}

func idsOf(
	jobs []downloadjob.Job,
) []string {
	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	return ids
}

func TestQueue_WaitingAndFinished(
	t *testing.T,
) {
	assert.Equal(t, []string{"downloading", "queued"}, idsOf(mixedQueue().Waiting()))
	assert.Equal(t, []string{"done", "failed"}, idsOf(mixedQueue().Finished()))
}

func TestQueue_Front(
	t *testing.T,
) {
	front, ok := mixedQueue().Front()
	assert.True(t, ok)
	assert.Equal(t, "downloading", front.ID)

	_, ok = downloadjob.Queue{}.Front()
	assert.False(t, ok)
}

func TestQueue_Find(
	t *testing.T,
) {
	job, ok := mixedQueue().Find("queued")
	assert.True(t, ok)
	assert.Equal(t, mixedQueue().Jobs[2], job)

	_, ok = mixedQueue().Find("other")
	assert.False(t, ok)
}

func TestQueue_Unfinished_SkipsTheFinishedJobsOfTheSameArrow(
	t *testing.T,
) {
	job, ok := mixedQueue().Unfinished("github.com/acme/shop@stable")
	assert.True(t, ok)
	assert.Equal(t, "queued", job.ID)

	_, ok = mixedQueue().Unfinished("github.com/acme/tool@stable")
	assert.False(t, ok)
}

func TestQueue_IsBehindAnother(
	t *testing.T,
) {
	const maps, server = domain.Namespace("github.com/acme/maps@stable"), domain.Namespace("github.com/acme/server@stable")
	update := downloadjob.Job{ID: "u", Namespace: maps, Stage: downloadjob.StageQueued}
	testCases := []struct {
		name  string
		other downloadjob.Job
		want  bool
	}{
		{"its arrow is installed by another job", downloadjob.Job{ID: "i", Namespace: maps, Stage: downloadjob.StageInstalling}, true},
		{"the other one has ended", downloadjob.Job{ID: "i", Namespace: maps, Stage: downloadjob.StageDone}, false},
		{"the other one is of another arrow", downloadjob.Job{ID: "i", Namespace: server, Stage: downloadjob.StageInstalling}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			queue := downloadjob.Queue{Jobs: []downloadjob.Job{tc.other, update}}

			assert.Equal(t, tc.want, queue.IsBehindAnother(update))
			assert.False(t, queue.IsBehindAnother(tc.other))
			assert.Contains(t, queue.Open(maps), update)
		})
	}
}
