package wizard

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestWizard_FetchedAhead_TheRunAsksTheServerForNothing(
	t *testing.T,
) {
	asked := atomic.Int64{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte("tool"))
	}))
	defer server.Close()
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)
	workDir := t.TempDir()
	req := RunRequest{
		Namespace: "github.com/acme/tool@v1",
		Method:    domain.MethodInstall,
		Steps:     []domainstep.Step{domainstep.NewFetchStep("fetch", server.URL+"/${REF}", "tool", "", "", true)},
		Variables: map[string]string{"REF": "v1"},
		WorkDir:   workDir,
		Holding:   filepath.Join(t.TempDir(), "held"),
	}
	whole := int64(len("tool"))

	size, err := w.FetchSize(t.Context(), req)
	require.NoError(t, err)
	assert.Equal(t, downloadjob.Size{Files: 1, Total: &whole}, size)

	var last downloadjob.Progress
	require.NoError(t, w.Fetch(t.Context(), req, func(progress downloadjob.Progress) { last = progress }))
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: whole, Total: &whole}, last)

	server.Close()
	before := asked.Load()
	record := collectEvents(w.Start(t.Context(), req))
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, record.Outcome)
	assert.Equal(t, before, asked.Load())
	got, err := os.ReadFile(filepath.Join(workDir, "tool"))
	require.NoError(t, err)
	assert.Equal(t, "tool", string(got))
}
