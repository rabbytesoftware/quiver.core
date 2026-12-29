package resolvers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
)

type httpFetcher struct {
	hosts hosts.Lookup
	waits throttle.Waits
}

func NewHTTP(
	lookup hosts.Lookup,
) Fetcher {
	return &httpFetcher{
		hosts: hosts.Or(lookup),
		waits: throttle.NewWaits(0),
	}
}

func (h *httpFetcher) CanResolve(
	namespace domain.Namespace,
) bool {
	_, ok := h.hosts(namespace)
	return ok
}

func (h *httpFetcher) Fetch(
	ctx context.Context,
	namespace domain.Namespace,
	filePaths []string,
	timeout time.Duration,
) ([]byte, string, error) {
	host, ok := h.hosts(namespace)
	if !ok {
		return nil, "", fmt.Errorf("%w: no host serves %s", ErrNotFound, namespace.Domain())
	}

	absence := fmt.Errorf("%w: no candidate filenames given", ErrNotFound)
	for _, filePath := range filePaths {
		data, err := h.fetchBranches(ctx, host, namespace, filePath, timeout)
		if err == nil {
			return data, filePath, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, "", err
		}
		absence = err
	}
	if namespace.Ref() == "" || len(filePaths) == 0 {
		return nil, "", absence
	}
	return nil, "", fmt.Errorf("%w: %w", ErrAbsentAtRef, absence)
}

func (h *httpFetcher) fetchBranches(
	ctx context.Context,
	host hosts.Host,
	namespace domain.Namespace,
	filePath string,
	timeout time.Duration,
) ([]byte, error) {
	absence := fmt.Errorf("%w: %s has no candidate branch", ErrNotFound, namespace.Domain())
	for _, branch := range branchesOf(host, namespace) {
		data, err := h.fetchRawFile(ctx, host, namespace, branch, filePath, timeout)
		if !errors.Is(err, ErrNotFound) {
			return data, err
		}
		absence = err
	}
	return nil, absence
}

func branchesOf(
	host hosts.Host,
	namespace domain.Namespace,
) []string {
	if ref := namespace.Ref(); ref != "" {
		return []string{ref}
	}
	return host.DefaultBranches()
}

func (h *httpFetcher) fetchRawFile(
	ctx context.Context,
	host hosts.Host,
	namespace domain.Namespace,
	branch string,
	filePath string,
	timeout time.Duration,
) ([]byte, error) {
	rawURL, err := host.RawFileURL(namespace, branch, filePath)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFetchFailed, err)
	}
	if err := StillAsked(h.waits, rawURL, time.Now()); err != nil {
		return nil, err
	}
	data, err := fetchHTTP(ctx, rawURL, timeout)
	h.waits.Note(hostOf(rawURL), err, time.Now())
	return data, err
}

func fetchHTTP(
	ctx context.Context,
	rawURL string,
	timeout time.Duration,
) (data []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %w", ErrFetchFailed, err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: GET %s: %w", ErrFetchFailed, rawURL, err)
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, rawURL)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, refusal(resp, rawURL)
	}
	return manifestOf(resp.Body, rawURL)
}

func manifestOf(
	body io.Reader,
	rawURL string,
) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, manifestLimit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read body: %w", ErrFetchFailed, err)
	}
	if len(data) > manifestLimit {
		return nil, fmt.Errorf("%w: %s: %d bytes at most", ErrManifestTooLarge, rawURL, manifestLimit)
	}
	return data, nil
}
