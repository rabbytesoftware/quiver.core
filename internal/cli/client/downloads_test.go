package client_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func TestDownloads_ReadsTheQueue(
	t *testing.T,
) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true,"data":{"paused":true,"jobs":[{"id":"a","stage":"queued"}]}}`)

	queue, err := newClient(t, srv).Downloads(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "GET /v0/download", rec.method+" "+rec.path)
	assert.Equal(t, download.QueueDTO{Paused: true, Jobs: []download.JobDTO{{ID: "a", Stage: "queued"}}}, queue)
}

func TestDownloads_EveryChangeHasItsRequest(
	t *testing.T,
) {
	testCases := []struct {
		name string
		call func(c *client.Client) error
		want string
	}{
		{"pause", func(c *client.Client) error { return c.PauseDownload(t.Context(), "a") }, "POST /v0/download/a/pause"},
		{"resume", func(c *client.Client) error { return c.ResumeDownload(t.Context(), "a") }, "POST /v0/download/a/resume"},
		{"move", func(c *client.Client) error { return c.MoveDownload(t.Context(), "a", 2) }, `POST /v0/download/a/move{"position":2}`},
		{"cancel", func(c *client.Client) error { return c.CancelDownload(t.Context(), "a") }, "DELETE /v0/download/a"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true}`)

			require.NoError(t, tc.call(newClient(t, srv)))

			assert.Equal(t, tc.want, rec.method+" "+rec.path+rec.body)
		})
	}
}

func TestSubscribeDownloads_DeliversTheQueue(
	t *testing.T,
) {
	srv, rec := wsDaemon(t, []string{`{"event":"queue","paused":true,"jobs":[]}`})

	events, err := newClient(t, srv).SubscribeDownloads(t.Context())

	require.NoError(t, err)
	assert.Equal(t, download.QueueEventDTO{
		Event: "queue", QueueDTO: download.QueueDTO{Paused: true, Jobs: []download.JobDTO{}},
	}, <-events)
	assert.Equal(t, "/v0/download", rec.path)
}

func TestDownloads_ACoreWithoutAQueue_HasNoDownloads(
	t *testing.T,
) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	c := newClient(t, srv)

	queue, err := c.Downloads(t.Context())
	require.NoError(t, err)
	assert.Equal(t, download.QueueDTO{Jobs: []download.JobDTO{}}, queue)

	events, err := c.SubscribeDownloads(t.Context())
	require.NoError(t, err)
	_, open := <-events
	assert.False(t, open)
}

func TestDownloads_AFailureThatIsNotAMissingQueue_StaysAFailure(
	t *testing.T,
) {
	srv, _ := fakeDaemon(t, http.StatusInternalServerError, `{"success":false,"error":"boom"}`)
	c := newClient(t, srv)

	_, err := c.Downloads(t.Context())
	require.EqualError(t, err, "boom")

	_, err = c.SubscribeDownloads(t.Context())
	assert.Equal(t, client.ExitConnection, client.ExitCode(err))
}
