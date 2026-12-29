package wizard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestStart_AHalfDownload_StaysUntilARunSucceeds(
	t *testing.T,
) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte("01234"))
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(server.Close)
	testCases := []struct {
		name          string
		exitOnFailure bool
		outcome       domainRuntime.ExecutionOutcome
		left          int
	}{
		{name: "a failed run keeps it", exitOnFailure: true, outcome: domainRuntime.ExecutionOutcomeFailed, left: 2},
		{name: "a finished one doesn't", outcome: domainRuntime.ExecutionOutcomeSuccess},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			req := newTestReq(domainstep.NewFetchStep("fetch", server.URL, "tool", "", "", tc.exitOnFailure))
			req.WorkDir = t.TempDir()
			exec := newTestWizard(t).Start(context.Background(), req)
			for range exec.Events() {
				continue
			}

			assert.Equal(t, tc.outcome, exec.Outcome())
			entries, err := os.ReadDir(req.WorkDir)
			require.NoError(t, err)
			assert.Len(t, entries, tc.left)
		})
	}
}

func TestStart_ACancelledDownload_EndsTheRunAsCancelled(
	t *testing.T,
) {
	asked := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(
		_ http.ResponseWriter,
		r *http.Request,
	) {
		asked <- struct{}{}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	w := newTestWizard(t)
	req := newTestReq(domainstep.NewFetchStep("fetch", server.URL, "tool", "", "", false))
	req.WorkDir = t.TempDir()
	exec := w.Start(context.Background(), req)
	<-asked

	require.NoError(t, w.Downloads().Cancel(req.Namespace.String()))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, collectEvents(exec).Outcome)
}
