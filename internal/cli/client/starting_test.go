package client_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func coreThatSays(
	t *testing.T,
	status int,
	body string,
) *client.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	c, err := client.New(server.URL)
	require.NoError(t, err)
	return c
}

func TestHealth_TellsACoreThatIsStartingFromOneThatFails(
	t *testing.T,
) {
	tests := map[string]struct {
		status   int
		body     string
		starting bool
		want     string
	}{
		"starting":        {http.StatusServiceUnavailable, `{"status":"starting","reason":"wait"}`, true, "Core is starting: wait"},
		"another refusal": {http.StatusServiceUnavailable, `{"status":"full"}`, false, "full"},
		"no json":         {http.StatusServiceUnavailable, "busy", false, "busy"},
		"another status":  {http.StatusInternalServerError, `{"status":"starting"}`, false, "starting"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := coreThatSays(t, tc.status, tc.body).Health(t.Context())

			assert.Equal(t, tc.starting, client.IsStarting(err))
			assert.ErrorContains(t, err, tc.want)
		})
	}
}
