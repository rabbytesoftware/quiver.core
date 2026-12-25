package client

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

const handshakeTimeout = 10 * time.Second

func (c *Client) SubscribeRuntime(
	ctx context.Context,
	ns string,
) (<-chan apidto.ArrowRuntimeDTO, error) {
	return subscribe[apidto.ArrowRuntimeDTO](ctx, c, "/v0/runtime/"+encodeNS(ns))
}

func subscribe[T any](
	ctx context.Context,
	c *Client,
	path string,
) (<-chan T, error) {
	conn, err := c.dial(ctx, path)
	if err != nil {
		return nil, err
	}

	events := make(chan T)
	go pump(ctx, conn, events)
	return events, nil
}

func (c *Client) dial(
	ctx context.Context,
	path string,
) (*websocket.Conn, error) {
	conn, status, err := c.dialOnce(ctx, path)
	if status != http.StatusUnauthorized || c.onUnauthorized == nil {
		return conn, err
	}

	token, pairErr := c.onUnauthorized(ctx, c)
	if pairErr != nil {
		return nil, err
	}
	c.setToken(token)

	conn, _, err = c.dialOnce(ctx, path)
	return conn, err
}

func (c *Client) dialOnce(
	ctx context.Context,
	path string,
) (*websocket.Conn, int, error) {
	dialer := websocket.Dialer{HandshakeTimeout: handshakeTimeout}
	if c.socket != "" {
		dialer.NetDialContext = c.dialSocket
	}

	conn, resp, err := dialer.DialContext(ctx, c.wsURL+path, authHeader(c.getToken()))
	if err == nil {
		return conn, http.StatusSwitchingProtocols, nil
	}
	if resp == nil {
		return nil, 0, &ConnError{Server: c.baseURL, Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	return nil, resp.StatusCode, c.refused(resp, err)
}

func (c *Client) dialSocket(
	ctx context.Context,
	_ string,
	_ string,
) (net.Conn, error) {
	return gateway.Dial(ctx, c.socket)
}

func (c *Client) refused(
	resp *http.Response,
	err error,
) error {
	raw, readErr := io.ReadAll(resp.Body)
	isAnswer := readErr == nil && resp.StatusCode >= http.StatusBadRequest && resp.StatusCode != http.StatusUnauthorized
	if !isAnswer {
		return &ConnError{Server: c.baseURL, Err: err}
	}
	return c.decode(resp.StatusCode, raw, nil)
}

func authHeader(
	token string,
) http.Header {
	if token == "" {
		return nil
	}
	return http.Header{"Authorization": []string{"Bearer " + token}}
}

func pump[T any](
	ctx context.Context,
	conn *websocket.Conn,
	events chan<- T,
) {
	defer close(events)
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	for {
		_, frame, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if !forward(ctx, frame, events) {
			return
		}
	}
}

func forward[T any](
	ctx context.Context,
	frame []byte,
	events chan<- T,
) bool {
	var event T
	if json.Unmarshal(frame, &event) != nil {
		return true
	}
	select {
	case events <- event:
		return true
	case <-ctx.Done():
		return false
	}
}
