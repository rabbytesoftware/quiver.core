package client_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func answering(
	t *testing.T,
	status int,
	body string,
) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		assert.Equal(t, "/v0/runtime/github.com%2Fuser%2Fa/output?method=backup", r.URL.RequestURI())
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return newClient(t, srv)
}

func TestReadOutput_DecodesTheAnswer(
	t *testing.T,
) {
	c := answering(t, http.StatusOK, `{"success":true,"data":{"method":"backup","execution_id":"run-1","text":"done\n"}}`)

	got, err := c.ReadOutput(t.Context(), "github.com/user/a", "backup")

	require.NoError(t, err)
	assert.Equal(t, outputdto.DTO{Method: "backup", ExecutionID: "run-1", Text: "done\n"}, got)
}

func TestFollowOutput_GivesEveryEventThenCloses(
	t *testing.T,
) {
	srv, rec := wsDaemon(t, []string{
		`{"event":"output","method":"backup","execution_id":"run-1","text":"one\n"}`,
		`{"event":"ended","method":"backup","execution_id":"run-1"}`,
	})

	events, err := newClient(t, srv).FollowOutput(t.Context(), "github.com/user/a", "backup")
	require.NoError(t, err)
	first := <-events
	last := <-events
	_, more := <-events

	assert.Equal(t, outputdto.EventDTO{Event: "output", Method: "backup", ExecutionID: "run-1", Text: new("one\n")}, first)
	assert.Equal(t, outputdto.EventDTO{Event: "ended", Method: "backup", ExecutionID: "run-1"}, last)
	assert.False(t, more)
	assert.Equal(t, "/v0/runtime/github.com%2Fuser%2Fa/output", rec.path)
}

func TestOutput_OlderCore_SaysItCannotDoIt(
	t *testing.T,
) {
	c := answering(t, http.StatusNotFound, "404 page not found")

	_, read := c.ReadOutput(t.Context(), "github.com/user/a", "backup")
	_, followed := c.FollowOutput(t.Context(), "github.com/user/a", "backup")

	assert.Equal(t, client.ErrOutputUnsupported, read)
	assert.Equal(t, client.ErrOutputUnsupported, followed)
}

func TestFollowOutput_Refused_SaysWhatTheDaemonSaid(
	t *testing.T,
) {
	c := answering(t, http.StatusNotFound, `{"success":false,"error":"method has no output","code":"output_not_found"}`)

	_, err := c.FollowOutput(t.Context(), "github.com/user/a", "backup")

	assert.Equal(t, &client.APIError{
		Status: http.StatusNotFound, Code: "output_not_found", Message: "method has no output",
	}, err)
}
