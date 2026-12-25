package config

import (
	"net/http"
	"time"
)

const (
	DefaultMaxMemorySize = 20 * 1024 * 1024
	DefaultBufferSize    = 32 * 1024
	DefaultHTTPTimeout   = 30 * time.Second
	DefaultIdleTimeout   = 30 * time.Second
	DefaultLowestSpeed   = 1024
	DefaultSlowLimit     = 60 * time.Second
)

type Config struct {
	MaxMemorySize int64
	HTTPClient    *http.Client
	BufferSize    int
	IdleTimeout   time.Duration
	LowestSpeed   int64
	SlowLimit     time.Duration
	Now           func() time.Time
	After         func(
		limit time.Duration,
		then func(),
	) Timer
}

func startTimer(
	limit time.Duration,
	then func(),
) Timer {
	return time.AfterFunc(limit, then)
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
		BufferSize:  DefaultBufferSize,
		IdleTimeout: DefaultIdleTimeout,
		LowestSpeed: DefaultLowestSpeed,
		SlowLimit:   DefaultSlowLimit,
		Now:         time.Now,
		After:       startTimer,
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
