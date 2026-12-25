package runtime

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func TestToRun_AsksForTheMethod(
	t *testing.T,
) {
	asked := ""
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		asked = r.Method + " " + r.URL.EscapedPath()
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"success":true,"data":{"job_id":"job-1"}}`))
	}))
	t.Cleanup(srv.Close)
	cli, err := client.New(srv.URL)
	require.NoError(t, err)

	jobID, started, err := toRun("github.com/user/app", "update", nil)(t.Context(), cli)

	require.NoError(t, err)
	assert.Equal(t, "job-1", jobID)
	assert.True(t, started)
	assert.Equal(t, "POST /v0/runtime/github.com%2Fuser%2Fapp/update", asked)
}
