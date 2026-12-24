package strategies

import (
	"context"
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/errors"
)

func Size(
	ctx context.Context,
	cfg config.Config,
	url string,
) (*int64, error) {
	size, err := askWith(ctx, cfg.HTTPClient, http.MethodHead, url)
	if err != nil {
		return nil, errors.Op("Size", url, err)
	}
	if size != nil && *size > 0 {
		return size, nil
	}
	size, err = askWith(ctx, cfg.HTTPClient, http.MethodGet, url)
	return size, errors.Op("Size", url, err)
}

func askWith(
	ctx context.Context,
	client *http.Client,
	method string,
	url string,
) (*int64, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if method == http.MethodGet {
		req.Header.Set("Range", "bytes=0-0")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
		return contentLengthOf(resp), nil
	case http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		return byteRangeOf(resp.Header).total, nil
	default:
		return nil, nil
	}
}
