package ws_test

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/ws"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func downloadsServer(
	t *testing.T,
	downloads *mocks.DownloadService,
) (*ws.Handler, *httptest.Server) {
	t.Helper()
	handler := ws.NewHandler(ws.WithDownloads(downloads))
	router := gin.New()
	router.GET("/v0/download", handler.Downloads.Handle)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return handler, server
}

func TestDownloads_TheQueueOnConnectAndEveryChangeAfterIt(
	t *testing.T,
) {
	downloads := &mocks.DownloadService{Current: downloadjob.Queue{Paused: true}}
	handler, server := downloadsServer(t, downloads)
	conn := dial(t, server, "/v0/download")

	var connected, changed, progressed map[string]any
	readJSON(t, conn, &connected)
	handler.PushDownloads(apphub.DownloadEvent{Queue: downloadjob.Queue{}})
	readJSON(t, conn, &changed)
	handler.PushDownloads(apphub.DownloadEvent{
		JobID: "a", Progress: &downloadjob.Progress{Files: 1, Received: 5, Total: new(int64(10)), Rate: 5, ETASeconds: new(int64(1))},
	})
	readJSON(t, conn, &progressed)

	assert.Equal(t, map[string]any{"event": "queue", "paused": true, "jobs": []any{}}, connected)
	assert.Equal(t, map[string]any{"event": "queue", "paused": false, "jobs": []any{}}, changed)
	assert.Equal(t, map[string]any{
		"event": "progress", "job_id": "a", "received": 5.0, "total": 10.0, "rate": 5.0, "eta_seconds": 1.0,
	}, progressed)
}

func TestDownloads_AQueueThatCannotBeRead_StillFollowsTheChanges(
	t *testing.T,
) {
	handler, server := downloadsServer(t, &mocks.DownloadService{Err: assert.AnError})
	conn := dial(t, server, "/v0/download")
	handler.Downloads.WaitRegistered()

	handler.PushDownloads(apphub.DownloadEvent{Queue: downloadjob.Queue{Paused: true}})

	var changed map[string]any
	readJSON(t, conn, &changed)
	require.Equal(t, map[string]any{"event": "queue", "paused": true, "jobs": []any{}}, changed)
}
