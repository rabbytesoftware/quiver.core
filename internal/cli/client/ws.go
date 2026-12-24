package client

import (
	"context"
	"encoding/json"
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
	conn, err := c.dialStream(ctx, c.dialer(), c.wsURL+path)
	if err != nil {
		return nil, err
	}
	events := make(chan T)
	go pump(ctx, conn, events)
	return events, nil
}

func (c *Client) dialer() websocket.Dialer {
	dialer := websocket.Dialer{HandshakeTimeout: handshakeTimeout}
	if c.socket == "" {
		return dialer
	}
	dialer.NetDialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return gateway.Dial(ctx, c.socket)
	}
	return dialer
}

func (c *Client) dialStream(
	ctx context.Context,
	dialer websocket.Dialer,
	url string,
) (*websocket.Conn, error) {
	conn, resp, err := dialer.DialContext(ctx, url, authHeader(c.getToken()))
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err == nil {
		return conn, nil
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized || c.onUnauthorized == nil {
		return nil, c.handshakeError(resp, err)
	}

	token, pairErr := c.onUnauthorized(ctx, c)
	if pairErr != nil {
		return nil, &ConnError{Server: c.baseURL, Err: err}
	}
	c.setToken(token)

	conn, resp, err = dialer.DialContext(ctx, url, authHeader(c.getToken()))
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, c.handshakeError(resp, err)
	}
	return conn, nil
}

func (c *Client) handshakeError(
	resp *http.Response,
	err error,
) error {
	if resp == nil {
		return &ConnError{Server: c.baseURL, Err: err}
	}
	return &ConnError{Server: c.baseURL, Err: &APIError{Status: resp.StatusCode, Message: err.Error()}}
}

// authHeader builds the WebSocket handshake header carrying token, or nil
// when there is nothing to send.
func authHeader(token string) http.Header {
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
		if !deliver(ctx, frame, events) {
			return
		}
	}
}

func deliver[T any](
	ctx context.Context,
	frame []byte,
	events chan<- T,
) bool {
	event := new(T)
	if json.Unmarshal(frame, event) != nil {
		return true
	}
	select {
	case events <- *event:
		return true
	case <-ctx.Done():
		return false
	}
}
