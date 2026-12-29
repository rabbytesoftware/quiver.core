package config

import (
	"net/http"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/internal/line"
)

const (
	DefaultMaxMemorySize = 20 * 1024 * 1024
	DefaultBufferSize    = 32 * 1024
	DefaultHTTPTimeout   = 30 * time.Second

	MarkSuffix = ".mark"
)

type Config struct {
	MaxMemorySize int64
	HTTPClient    *http.Client
	BufferSize    int
	Line          line.Line
	Owner         string
	TurnTimeout   time.Duration
}

func Default() Config {
	return Config{
		MaxMemorySize: DefaultMaxMemorySize,
		HTTPClient: &http.Client{
			Timeout: DefaultHTTPTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		BufferSize: DefaultBufferSize,
	}
}

type Option func(*Config)

func WithHTTPClient(client *http.Client) Option {
	return func(c *Config) {
		if client != nil {
			c.HTTPClient = client
		}
	}
}

// WithTimeout overrides the HTTP client's Timeout for downloads.
// Pass 0 to disable the client-level timeout entirely and rely on the
// request context deadline — the correct setting when a step timeout is set.
func WithTimeout(d time.Duration) Option {
	return func(c *Config) {
		c.HTTPClient.Timeout = d
	}
}

func WithTurnTimeout(
	limit time.Duration,
) Option {
	return func(c *Config) {
		c.HTTPClient.Timeout = 0
		c.TurnTimeout = limit
	}
}

// WithoutRedirects stops the HTTP client from following redirects, so the
// caller receives the 3xx response itself and can read its Location header.
// Apply it after WithHTTPClient, which replaces the client wholesale.
func WithoutRedirects() Option {
	return func(c *Config) {
		c.HTTPClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
}

func WithMaxMemorySize(size int64) Option {
	return func(c *Config) {
		if size > 0 {
			c.MaxMemorySize = size
		}
	}
}

func WithBufferSize(size int) Option {
	return func(c *Config) {
		if size > 0 {
			c.BufferSize = size
		}
	}
}
