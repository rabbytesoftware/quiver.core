package resolvers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
)

type busyHost struct {
	hosts.Host
	url string
}

func (h busyHost) RawFileURL(
	_ domain.Namespace,
	ref string,
	file string,
) (string, error) {
	return h.url + "/" + ref + "/" + file, nil
}

func (h busyHost) DefaultBranches() []string {
	return []string{"main", "master"}
}

func serveRefusals(
	t *testing.T,
	status int,
	after string,
) (string, <-chan string) {
	t.Helper()
	asked := make(chan string, 100)
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		asked <- r.URL.Path
		w.Header().Set("Retry-After", after)
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server.URL, asked
}

func everyHostIs(
	url string,
) hosts.Lookup {
	return func(
		domain.Namespace,
	) (hosts.Host, bool) {
		return busyHost{url: url}, true
	}
}

func TestHTTPFetcher_AnyFailureEndsTheAsking(
	t *testing.T,
) {
	url, asked := serveRefusals(t, http.StatusBadGateway, "")

	_, _, err := NewHTTP(everyHostIs(url)).
		Fetch(context.Background(), "github.com/user/repo", []string{"ARROW.md", "arrow.yaml"}, time.Minute)

	require.ErrorIs(t, err, ErrFetchFailed)
	assert.Len(t, asked, 1)
}

func serveBytes(
	t *testing.T,
	size int,
) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		_, _ = w.Write(make([]byte, size))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestHTTPFetcher_ManifestSize(
	t *testing.T,
) {
	testCases := []struct {
		name string
		size int
		want error
	}{
		{name: "as large as it may be", size: manifestLimit},
		{name: "one byte more", size: manifestLimit + 1, want: ErrManifestTooLarge},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			_, _, err := NewHTTP(everyHostIs(serveBytes(t, tc.size))).
				Fetch(context.Background(), "github.com/user/repo", []string{"ARROW.md"}, time.Minute)

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestHTTPFetcher_HostThatAsksToWait_IsAskedOnce(
	t *testing.T,
) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(
			t *testing.T,
		) {
			url, asked := serveRefusals(t, status, "40")
			fetcher := NewHTTP(everyHostIs(url))

			_, _, err := fetcher.Fetch(context.Background(), "github.com/user/repo", []string{"ARROW.md", "arrow.yaml"}, time.Minute)

			var busy *HostBusyError
			require.ErrorAs(t, err, &busy)
			assert.Equal(t, 40*time.Second, busy.RetryAfter)
			require.ErrorIs(t, err, ErrFetchFailed)
			assert.Len(t, asked, 1)
			assert.ErrorContains(t, err, "the host asks to wait 40s")
		})
	}
}

func TestHTTPFetcher_HostThatAskedToWait_IsLeftAlone(
	t *testing.T,
) {
	url, asked := serveRefusals(t, http.StatusTooManyRequests, "40")
	fetcher := NewHTTP(everyHostIs(url))
	var answers []bool
	for _, member := range []domain.Namespace{"github.com/user/one", "github.com/user/two"} {
		_, _, err := fetcher.Fetch(context.Background(), member, []string{"ARROW.md"}, time.Minute)
		answers = append(answers, errors.As(err, new(*HostBusyError)))
	}

	assert.Equal(t, []bool{true, true}, answers)
	assert.Len(t, asked, 1)
}

func TestConstraintResolver_HostThatAskedToWait_IsLeftAlone(
	t *testing.T,
) {
	url, asked := serveRefusals(t, http.StatusTooManyRequests, "40")
	lister := newCR(time.Minute)
	var answers []bool
	for _, member := range []string{"/one", "/two"} {
		_, err := lister.refsWithCloneURL(context.Background(), url+member)
		answers = append(answers, errors.As(err, new(*HostBusyError)))
	}

	assert.Equal(t, []bool{true, true}, answers)
	assert.Len(t, asked, 1)
}

func TestConstraintResolver_HostThatAsksToWait(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		status   int
		wantBusy bool
	}{
		{name: "asks to wait", status: http.StatusTooManyRequests, wantBusy: true},
		{name: "only fails", status: http.StatusBadGateway},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			url, _ := serveRefusals(t, tc.status, "40")

			_, err := newCR(time.Minute).refsWithCloneURL(context.Background(), url)

			require.Error(t, err)
			var busy *HostBusyError
			assert.Equal(t, tc.wantBusy, errors.As(err, &busy))
		})
	}
}

func TestGitFetcher_HostThatAsksToWait(
	t *testing.T,
) {
	url, _ := serveRefusals(t, http.StatusTooManyRequests, "40")
	_, listing := newCR(time.Minute).listRefsPeeling(context.Background(), url, gogit.IgnorePeeled)

	err := wrapFetchErr(listing, url)

	var busy *HostBusyError
	require.ErrorAs(t, err, &busy)
	assert.Equal(t, 40*time.Second, busy.RetryAfter)
}
