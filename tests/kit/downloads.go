//go:build integration

package kit

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

func (e *Env) WaitForIdleQueue(
	t *testing.T,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), jobDeadline)
	defer cancel()
	events, err := e.CLIClient(t).SubscribeDownloads(ctx)
	require.NoError(t, err)
	last := []download.JobDTO{}
	for event := range events {
		last = event.Jobs
		if !slices.ContainsFunc(last, unfinished) {
			return
		}
	}
	require.FailNow(t, "the queue never came to rest", "last seen: %+v", last)
}

func unfinished(
	job download.JobDTO,
) bool {
	return !Finished(job)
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

func WaitForArrowState(
	t *testing.T,
	connected *client.Client,
	ns string,
	want domain.ArrowState,
) {
	t.Helper()
	waitForRow(t, connected, ns, string(want), func(
		row dto.ArrowRuntimeDTO,
	) bool {
		return row.State == string(want)
	})
}

func WaitForStep(
	t *testing.T,
	connected *client.Client,
	ns string,
) {
	t.Helper()
	waitForRow(t, connected, ns, "a step with its process on record", func(
		row dto.ArrowRuntimeDTO,
	) bool {
		return row.ActiveRun != nil && row.ActiveRun.PID > 0
	})
}

func waitForRow(
	t *testing.T,
	connected *client.Client,
	ns string,
	want string,
	accept func(
		row dto.ArrowRuntimeDTO,
	) bool,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), jobDeadline)
	defer cancel()
	events, err := connected.SubscribeRuntime(ctx, ns)
	require.NoError(t, err)
	if accept(rowNow(t, connected, ns)) {
		return
	}
	for event := range events {
		if accept(event) {
			return
		}
	}
	require.FailNow(t, "the arrow never came where it was expected", "%s", want)
}

func rowNow(
	t *testing.T,
	connected *client.Client,
	ns string,
) dto.ArrowRuntimeDTO {
	t.Helper()
	row, err := connected.GetRuntime(t.Context(), ns)
	refused := &client.APIError{}
	if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		return dto.ArrowRuntimeDTO{}
	}
	require.NoError(t, err)
	return row
}

func WaitReceived(
	t *testing.T,
	connected *client.Client,
	jobID string,
	received int64,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), jobDeadline)
	defer cancel()
	events, err := connected.SubscribeDownloads(ctx)
	require.NoError(t, err)
	last := download.JobDTO{}
	for range events {
		queue, err := connected.Downloads(ctx)
		require.NoError(t, err)
		if last, _ = jobIn(queue.Jobs, jobID, last); last.Received == received {
			return
		}
	}
	require.FailNow(t, "the job never received what was expected", "last seen: %+v", last)
}
