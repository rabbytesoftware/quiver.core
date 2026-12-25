package client

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
)

var ErrOutputUnsupported = errors.New("this Core is too old to show what a method printed")

func (c *Client) ReadOutput(
	ctx context.Context,
	ns string,
	method string,
) (outputdto.DTO, error) {
	var out outputdto.DTO
	err := c.do(ctx, http.MethodGet, outputPath(ns, method), nil, &out)
	return out, unlessKnown(err)
}

func (c *Client) FollowOutput(
	ctx context.Context,
	ns string,
	method string,
) (<-chan outputdto.EventDTO, error) {
	events, err := subscribe[outputdto.EventDTO](ctx, c, outputPath(ns, method))
	return events, unlessKnown(err)
}

func unlessKnown(
	err error,
) error {
	refused, ok := errors.AsType[*APIError](err)
	if !ok || refused.Status != http.StatusNotFound || refused.Code != "" {
		return err
	}
	return ErrOutputUnsupported
}

func outputPath(
	ns string,
	method string,
) string {
	return "/v0/runtime/" + encodeNS(ns) + "/output?method=" + url.QueryEscape(method)
}
