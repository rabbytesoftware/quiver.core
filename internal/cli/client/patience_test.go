package client

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPFor_AnUninstallMayTakeAsLongAsItsExtensions(
	t *testing.T,
) {
	testCases := []struct {
		path string
		want time.Duration
	}{
		{"/v0/runtime/github.com%2Facme%2Fserver/uninstall", 0},
		{"/v0/runtime/github.com%2Facme%2Fserver/stop", 30 * time.Second},
		{"/v0/arrow/github.com%2Facme%2Funinstall", 30 * time.Second},
	}
	for _, tc := range testCases {
		t.Run(tc.path, func(t *testing.T) {
			client, err := New("tcp://127.0.0.1:1")
			require.NoError(t, err)

			assert.Equal(t, tc.want, client.httpFor(tc.path).Timeout)
			assert.Equal(t, 30*time.Second, client.http.Timeout)
		})
	}
}
