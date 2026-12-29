//go:build integration && !windows

package selfupdate_test

import (
	"context"
	"io"
	"net"
	"net/http"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

const (
	startedByVariable = "QUIVER_STARTED_BY"
	starterID         = "0f8b2c1e-quiver"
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
