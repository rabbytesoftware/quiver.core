package client_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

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
			server := httptest.NewServer(http.HandlerFunc(func(
				w http.ResponseWriter,
				_ *http.Request,
			) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)
			c, err := client.New(server.URL)
			require.NoError(t, err)

			err = c.Health(t.Context())

			assert.Equal(t, tc.starting, client.IsStarting(err))
			assert.ErrorContains(t, err, tc.want)
		})
	}
}
