package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/switching"
)

func (c *Client) SwitchArrow(
	ctx context.Context,
	ns string,
	selector string,
	vars map[string]string,
) (jobID string, started bool, err error) {
	body, err := json.Marshal(switching.RequestDTO{Selector: selector, Variables: vars})
	if err != nil {
		return "", false, fmt.Errorf("client: marshal switch request: %w", err)
	}
	raw, started, err := c.doMutation(ctx, http.MethodPost, "/v0/arrow/"+encodeNS(ns)+"/switch", body)
	if err != nil || len(raw) == 0 {
		return "", started, err
	}
	accepted := download.AcceptedJobDTO{}
	if err := json.Unmarshal(raw, &accepted); err != nil {
		return "", started, fmt.Errorf("client: decode accepted job: %w", err)
	}
	return accepted.JobID, started, nil
}
