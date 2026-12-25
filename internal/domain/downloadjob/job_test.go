package downloadjob_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestJob_Names(
	t *testing.T,
) {
	testCases := []struct {
		name string
		job  downloadjob.Job
		want []domain.Namespace
	}{
		{name: "an update", job: downloadjob.Job{Namespace: "h/u/r@stable"}, want: []domain.Namespace{"h/u/r@stable"}},
		{
			name: "a switch", job: downloadjob.Job{Namespace: "h/u/r@stable", SwitchTo: "h/u/r@nightly"},
			want: []domain.Namespace{"h/u/r@stable", "h/u/r@nightly"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.job.Names())
		})
	}
}

func TestJob_Measured_TakesTheBytesAndLeavesTheRest(
	t *testing.T,
) {
	total := int64(100)
	job := downloadjob.Job{ID: "a", Stage: downloadjob.StageDownloading, Files: 1}

	measured := job.Measured(downloadjob.Progress{Files: 2, Received: 40, Total: &total, Rate: 5})

	assert.Equal(t, downloadjob.Job{ID: "a", Stage: downloadjob.StageDownloading, Files: 2, Received: 40, Total: &total}, measured)
	assert.Equal(t, 1, job.Files)
}
