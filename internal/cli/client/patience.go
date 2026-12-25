package client

import (
	"net/http"
	"strings"
)

const uninstallPath = "/uninstall"

func (c *Client) httpFor(
	path string,
) *http.Client {
	if !strings.HasSuffix(path, uninstallPath) {
		return c.http
	}
	patient := *c.http
	patient.Timeout = 0
	return &patient
}
