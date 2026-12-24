//go:build integration && !windows

package selfupdate_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

const (
	startedByVariable = "QUIVER_STARTED_BY"
	starterID         = "0f8b2c1e-quiver"
	printsItsEnviron  = `schema: "arrow@v0"
metadata:
  name: quiver-test.prints-its-environ
  description: Prints the environment its program gets
  version: "1.0.0"
targets:
  "*":
    lifecycle:
      execute:
        - type: run
          command: "env"
          title: Execute
          timeout: 30s
          exit_on_failure: true
`
)

func (d *daemon) health() string {
	d.t.Helper()
	asker := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(
			ctx context.Context,
			_ string,
			_ string,
		) (net.Conn, error) {
			return gateway.Dial(ctx, d.socket)
		},
	}}
	response, err := asker.Get("http://quiver/v0/health")
	require.NoError(d.t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(d.t, err)
	return string(body)
}

func TestStartedBy_AnArrowsProgram_NeverSeesIt(
	t *testing.T,
) {
	const ns = "github.com/quiver-test/prints-its-environ@v1"
	t.Setenv(startedByVariable, starterID)
	t.Setenv("QUIVER_TEST_SEEN", "yes")
	d := startOldDaemon(t, buildBinaries(t))
	c := d.client()
	require.NoError(t, c.SeedArrowManifest(t.Context(), ns, []byte(printsItsEnviron)))
	_, _, err := c.ExecuteMethod(t.Context(), ns, "install", nil)
	require.NoError(t, err)
	d.waitFor(60*time.Second, "the arrow to be installed", func(
		c *client.Client,
	) bool {
		rt, err := c.GetRuntime(t.Context(), ns)
		return err == nil && rt.State == "ready"
	})
	_, _, err = c.ExecuteMethod(t.Context(), ns, "execute", nil)
	require.NoError(t, err)
	d.waitFor(60*time.Second, "its program to end", func(
		c *client.Client,
	) bool {
		rt, err := c.GetRuntime(t.Context(), ns)
		return err == nil && rt.LastReturn != nil && rt.LastReturn.Method == "_execute"
	})

	printed, err := c.ReadOutput(t.Context(), ns, "execute")

	require.NoError(t, err)
	assert.Contains(t, printed.Text, "QUIVER_TEST_SEEN=yes")
	assert.NotContains(t, printed.Text, startedByVariable)
	assert.JSONEq(t, `{"status":"ok","started_by":"`+starterID+`"}`, d.health())
}
