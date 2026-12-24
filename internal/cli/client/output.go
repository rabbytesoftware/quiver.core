package client

import (
	"context"
	"net/http"
	"net/url"

	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
)

func (c *Client) ReadOutput(
	ctx context.Context,
	ns string,
	method string,
) (outputdto.DTO, error) {
	var out outputdto.DTO
	err := c.do(ctx, http.MethodGet, outputPath(ns, method), nil, &out)
	return out, err
}

func (c *Client) FollowOutput(
	ctx context.Context,
	ns string,
	method string,
) (<-chan outputdto.EventDTO, error) {
	return subscribe[outputdto.EventDTO](ctx, c, outputPath(ns, method))
}

func outputPath(
	ns string,
	method string,
) string {
	return "/v0/runtime/" + encodeNS(ns) + "/output?method=" + url.QueryEscape(method)
}
