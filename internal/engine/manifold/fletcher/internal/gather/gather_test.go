package gather_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/gather"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

const deadlockGuard = 10 * time.Second

type rendezvous struct {
	pageWaitsFor []chan struct{}
	signals      map[string]chan struct{}
	pageSaw      chan error
	once         sync.Map
}

func (r *rendezvous) onRequest(
	req *http.Request,
) bool {
	if signal, ok := r.signals[req.URL.Path]; ok {
		once, _ := r.once.LoadOrStore(req.URL.Path, &sync.Once{})
		once.(*sync.Once).Do(func() { close(signal) })
	}
	if req.URL.Path != repoPagePath {
		return true
	}
	for _, wait := range r.pageWaitsFor {
		select {
		case <-wait:
		case <-req.Context().Done():
			r.pageSaw <- req.Context().Err()
			return false
		}
	}
	r.pageSaw <- nil
	return true
}

func TestDrafter_Draft_FetchesPageReadmeAndIconsConcurrently(t *testing.T) {
	iconAsked := make(chan struct{})
	readmeAsked := make(chan struct{})
	meet := &rendezvous{
		pageWaitsFor: []chan struct{}{iconAsked, readmeAsked},
		signals: map[string]chan struct{}{
			"/raw/" + testTag + "/src-tauri/icons/icon.png": iconAsked,
			"/raw/" + testTag + "/README.md":                readmeAsked,
		},
		pageSaw: make(chan error, 1),
	}
	host := &stubHost{
		assets:    realAssets(),
		page:      pageWith("og:description", "Tool description."),
		files:     map[string][]byte{"README.md": []byte("# Tool\n\nFast.\n")},
		onRequest: meet.onRequest,
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadlockGuard)
	defer cancel()

	manifest, err := newDrafter(t, host, picker.New()).Draft(ctx, testNS, testTag)

	require.NoError(t, err)
	require.NoError(t, <-meet.pageSaw)
	assert.Contains(t, parse(t, manifest).Readme, "Fast.")
}

func TestDrafter_Draft_WithoutAUsableReleaseAsksForNothingElse(
	t *testing.T,
) {
	testCases := []struct {
		name string
		host *stubHost
		want error
	}{
		{name: "no release", host: &stubHost{assets: []domain.ReleaseAsset{}}, want: models.ErrNotFletchable},
		{name: "a host that fails", host: &stubHost{assetsErr: errBoom}, want: errBoom},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			var asked atomic.Int64
			tc.host.onRequest = func(
				_ *http.Request,
			) bool {
				asked.Add(1)
				return true
			}

			_, err := newDrafter(t, tc.host, picker.New()).Draft(context.Background(), testNS, testTag)

			require.ErrorIs(t, err, tc.want)
			assert.Zero(t, asked.Load())
		})
	}
}

func TestDrafter_Draft_AssetFailureWinsOverPageAndReadme(t *testing.T) {
	host := &stubHost{
		assets:     []domain.ReleaseAsset{},
		pageStatus: http.StatusInternalServerError,
		fileStatus: map[string]int{"README.md": http.StatusInternalServerError},
	}

	_, err := newDrafter(t, host, picker.New()).Draft(context.Background(), testNS, testTag)

	require.ErrorIs(t, err, models.ErrNotFletchable)
	assert.NotErrorIs(t, err, resolver.ErrFetchFailed)
}

func TestDrafter_Draft_LooksForAnIconOnTheReleaseAndOnTheBranchTheRepositoryHas(
	t *testing.T,
) {
	const table = 56
	unknown := models.Releases{DefaultBranch: func(
		context.Context,
		domain.Namespace,
	) (string, string, error) {
		return "", "", errBoom
	}}
	testCases := []struct {
		name     string
		releases models.Releases
		want     map[string]int
	}{
		{name: "a branch the host knows", releases: branchedAt("trunk"), want: map[string]int{testTag: table, "trunk": table}},
		{name: "no branch is known", releases: unknown, want: map[string]int{testTag: table, "main": table}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			host := &stubHost{assets: realAssets(), page: pageWith("og:description", "d")}
			host.start(t)
			var mu sync.Mutex
			asked := map[string]int{}
			host.onRequest = func(
				r *http.Request,
			) bool {
				ref, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/raw/"), "/")
				if !isIconProbe(path) {
					return true
				}
				mu.Lock()
				defer mu.Unlock()
				asked[ref]++
				return true
			}

			_, err := gather.New(lookupOf(host), picker.New(), tc.releases, testTimeout).Draft(context.Background(), testNS, testTag)

			require.NoError(t, err)
			assert.Equal(t, tc.want, asked)
		})
	}
}
