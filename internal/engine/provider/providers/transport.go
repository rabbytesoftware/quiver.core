package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	fnsconfig "github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
)

type transport struct {
	host    string
	timeout time.Duration
	do      DoFunc
	// follow issues the request whose answer is the redirect itself, so it must
	// not follow one. A test that supplies Do owns both: its canned response is
	// already whatever the host would have replied.
	follow DoFunc
	now    func() time.Time
	waits  *throttle.Waits
}

func newTransport(
	cfg Config,
) transport {
	do, follow := cfg.Do, cfg.Do
	if do == nil {
		do, follow = defaultDo, redirectDo
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return transport{
		host:    cfg.Host,
		timeout: cfg.Timeout,
		do:      do,
		follow:  follow,
		now:     now,
		waits:   &throttle.Waits{Shortest: time.Minute},
	}
}

func defaultDo(
	ctx context.Context,
	req fns.Request,
) (fns.Response, error) {
	return fns.Do(ctx, req)
}

// redirectDo hands back the 3xx itself rather than what it points at: the
// Location header is the whole answer, and following it would spend a second
// request on a page nobody reads.
func redirectDo(
	ctx context.Context,
	req fns.Request,
) (fns.Response, error) {
	return fns.Do(ctx, req, fnsconfig.WithoutRedirects())
}

func (t transport) get(
	ctx context.Context,
	rawURL string,
	headers http.Header,
) ([]byte, error) {
	if err := stillLimited(t.waits, t.host, t.now()); err != nil {
		return nil, err
	}
	ctx, cancel := t.bound(ctx)
	defer cancel()

	resp, err := t.do(ctx, fns.Request{
		Method:  http.MethodGet,
		URL:     rawURL,
		Headers: headers,
	})
	if err != nil {
		return nil, fmt.Errorf("provider %s: search: %w", t.host, err)
	}

	if err := t.classify(resp); err != nil {
		t.waits.Note(t.host, err, t.now())
		return nil, err
	}
	return resp.Body, nil
}

func (t transport) fetch(
	ctx context.Context,
	rawURL string,
	headers http.Header,
) (fns.Response, error) {
	ctx, cancel := t.bound(ctx)
	defer cancel()

	return t.do(ctx, fns.Request{
		Method:  http.MethodGet,
		URL:     rawURL,
		Headers: headers,
	})
}

// redirect issues one bounded GET and returns the response unclassified: this
// exchange succeeds with a 3xx, which every other request treats as a failure.
func (t transport) redirect(
	ctx context.Context,
	rawURL string,
) (fns.Response, error) {
	ctx, cancel := t.bound(ctx)
	defer cancel()

	resp, err := t.follow(ctx, fns.Request{
		Method: http.MethodGet,
		URL:    rawURL,
	})
	if err != nil {
		return fns.Response{}, err
	}
	return resp, nil
}

// bound applies the provider's own timeout, so a hung host cannot hold a whole
// discovery pass open. A zero timeout leaves the caller's deadline alone.
func (t transport) bound(
	ctx context.Context,
) (context.Context, context.CancelFunc) {
	if t.timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, t.timeout)
}

func (t transport) classify(
	resp fns.Response,
) error {
	if resp.Status >= http.StatusOK && resp.Status < http.StatusMultipleChoices {
		return nil
	}

	if wait, isAsked := throttle.Asked(resp.Status, resp.Headers, t.now()); isAsked {
		return &RateLimitedError{Host: t.host, RetryAfter: wait}
	}
	if resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden {
		return &UnauthorizedError{Host: t.host}
	}
	return fmt.Errorf("provider %s: http %d", t.host, resp.Status)
}

// withLimit appends the page size the host understands, leaving the URL alone
// when no limit was asked for.
func withLimit(
	rawURL string,
	limit int,
) string {
	if limit <= 0 {
		return rawURL
	}

	separator := "?"
	if strings.Contains(rawURL, "?") {
		separator = "&"
	}
	return rawURL + separator + "per_page=" + strconv.Itoa(limit)
}

// withSort asks the host to order its answer by the named field, most first.
// A name the host API does not define is dropped rather than forwarded, so a
// typo costs the ordering and never the request.
func withSort(
	rawURL string,
	sort string,
) string {
	if sort != "stars" && sort != "updated" {
		return rawURL
	}

	separator := "?"
	if strings.Contains(rawURL, "?") {
		separator = "&"
	}
	return rawURL + separator + "sort=" + sort + "&order=desc"
}

func buildSearchURL(
	template string,
	query string,
	topic string,
) string {
	return strings.NewReplacer(
		"{query}", url.QueryEscape(query),
		"{topic}", url.QueryEscape(topic),
	).Replace(template)
}
