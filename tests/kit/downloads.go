//go:build integration

package kit

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

const jobDeadline = 120 * time.Second

func (e *Env) CLIClient(
	t *testing.T,
) *client.Client {
	t.Helper()
	connected, err := client.New("unix://" + e.socketPath)
	require.NoError(t, err)
	return connected
}

func Begin(
	t *testing.T,
	connected *client.Client,
	ns string,
	method string,
) (jobID string) {
	t.Helper()
	jobID, started, err := connected.ExecuteMethod(t.Context(), ns, method, nil)
	require.NoError(t, err)
	require.True(t, started)
	require.NotEmpty(t, jobID)
	return jobID
}

func WaitForJob(
	t *testing.T,
	connected *client.Client,
	jobID string,
	accept func(job download.JobDTO) bool,
) download.JobDTO {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), jobDeadline)
	defer cancel()
	events, err := connected.SubscribeDownloads(ctx)
	require.NoError(t, err)
	last := download.JobDTO{}
	for event := range events {
		found := false
		if last, found = jobIn(event.Jobs, jobID, last); found && accept(last) {
			return last
		}
	}
	require.FailNow(t, "the job never came where it was expected", "last seen: %+v", last)
	return last
}

func jobIn(
	jobs []download.JobDTO,
	jobID string,
	last download.JobDTO,
) (download.JobDTO, bool) {
	for _, job := range jobs {
		if job.ID == jobID {
			return job, true
		}
	}
	return last, false
}

func Finished(
	job download.JobDTO,
) bool {
	return job.FinishedAt != nil
}

func InStage(
	stage string,
) func(job download.JobDTO) bool {
	return func(job download.JobDTO) bool { return job.Stage == stage }
}

func WaitReceived(
	t *testing.T,
	connected *client.Client,
	jobID string,
	received int,
) {
	t.Helper()
	require.EventuallyWithT(t, func(check *assert.CollectT) {
		queue, err := connected.Downloads(t.Context())
		require.NoError(check, err)
		job, found := jobIn(queue.Jobs, jobID, download.JobDTO{})
		require.True(check, found)
		require.Equal(check, int64(received), job.Received)
	}, jobDeadline, pollTick)
}
