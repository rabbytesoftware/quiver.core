package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

const downloadsPath = "/v0/download"

func (c *Client) Downloads(
	ctx context.Context,
) (download.QueueDTO, error) {
	var out download.QueueDTO
	err := c.do(ctx, http.MethodGet, downloadsPath, nil, &out)
	return out, err
}

func (c *Client) PauseDownload(
	ctx context.Context,
	id string,
) error {
	return c.do(ctx, http.MethodPost, downloadPath(id)+"/pause", nil, nil)
}

func (c *Client) ResumeDownload(
	ctx context.Context,
	id string,
) error {
	return c.do(ctx, http.MethodPost, downloadPath(id)+"/resume", nil, nil)
}

func (c *Client) MoveDownload(
	ctx context.Context,
	id string,
	position int,
) error {
	body, err := json.Marshal(download.MoveRequestDTO{Position: &position})
	if err != nil {
		return fmt.Errorf("client: marshal move request: %w", err)
	}
	return c.do(ctx, http.MethodPost, downloadPath(id)+"/move", body, nil)
}

func (c *Client) CancelDownload(
	ctx context.Context,
	id string,
) error {
	return c.do(ctx, http.MethodDelete, downloadPath(id), nil, nil)
}

func (c *Client) SubscribeDownloads(
	ctx context.Context,
) (<-chan download.QueueEventDTO, error) {
	return subscribe[download.QueueEventDTO](ctx, c, downloadsPath)
}

func downloadPath(
	id string,
) string {
	return downloadsPath + "/" + encodeNS(id)
}
