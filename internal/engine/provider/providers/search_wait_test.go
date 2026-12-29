package providers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
)

func TestSearch_AHostThatAsksToWait_IsLeftAloneUntilThen(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		status  int
		headers map[string]string
		after   time.Duration
		want    error
		asked   int
	}{
		{name: "before the end", status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": "3600"}, after: 59 * time.Minute, want: &RateLimitedError{Host: "github.com", RetryAfter: time.Minute}, asked: 1},
		{name: "after it", status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": "3600"}, after: time.Hour, asked: 2},
		{name: "a minute when it names no time", status: http.StatusTooManyRequests, after: 59 * time.Second, want: &RateLimitedError{Host: "github.com", RetryAfter: time.Second}, asked: 1},
		{name: "another failure stops nobody", status: http.StatusBadGateway, asked: 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			headers := http.Header{}
			for name, value := range tc.headers {
				headers.Set(name, value)
			}
			stub := &stubDoer{response: fns.Response{Status: tc.status, Headers: headers}}
			clock := fixedNow()
			cfg := githubConfig(stub)
			cfg.Now = func() time.Time { return clock }
			p := NewGitHub(cfg)
			_, err := p.Search(context.Background(), SearchRequest{Text: "x"})
			require.Error(t, err)
			clock, stub.response = clock.Add(tc.after), okBody(githubPayload)

			_, err = p.Search(context.Background(), SearchRequest{Text: "x", Unmarked: true})

			assert.Equal(t, tc.want, err)
			assert.Len(t, stub.requests, tc.asked)
		})
	}
}

func TestSearch_WhatAHostCannotSearch_WaitsToo(
	t *testing.T,
) {
	headers := http.Header{"Retry-After": []string{"3600"}}
	p := newGitLab(&stubDoer{response: fns.Response{Status: http.StatusTooManyRequests, Headers: headers}})
	unmarked := SearchRequest{Unmarked: true}
	_, before := p.Search(context.Background(), unmarked)
	_, err := p.Search(context.Background(), SearchRequest{Text: "x"})
	require.Error(t, err)

	_, after := p.Search(context.Background(), unmarked)

	require.ErrorIs(t, before, ErrSearchUnsupported)
	assert.Equal(t, &RateLimitedError{Host: "gitlab.com", RetryAfter: time.Hour}, after)
}
