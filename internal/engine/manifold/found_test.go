package manifold_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type rawFiles struct {
	manifold.Manifold
	at    map[string]error
	asked []string
}

func (r *rawFiles) ResolveFoundArrow(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	r.asked = append(r.asked, ns.Ref())
	if err := r.at[ns.Ref()]; err != nil {
		return nil, nil, "", err
	}
	return &domain.Arrow{Namespace: ns}, []byte("raw"), "ARROW.md", nil
}

const (
	followed = domain.Namespace("github.com/u/r@stable")
	commit   = "9dd0b18"
	release  = "v1.0.0"
)

func asNamed(
	m manifold.Manifold,
) error {
	_, _, _, err := m.ResolveArrow(context.Background(), followed)
	return err
}

func atCommit(
	m manifold.Manifold,
) error {
	_, _, _, err := m.ResolveArrowAtCommit(context.Background(), followed, release, commit)
	return err
}

func TestFound(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		resolve func(
			m manifold.Manifold,
		) error
		at    map[string]error
		asked []string
		err   error
	}{
		{name: "what is named", resolve: asNamed, asked: []string{"stable"}},
		{name: "at a commit", resolve: atCommit, asked: []string{commit}},
		{name: "at a commit the host does not serve", resolve: atCommit, at: map[string]error{commit: resolver.ErrNotFound}, asked: []string{commit, release}},
		{name: "a busy host", resolve: atCommit, at: map[string]error{commit: &resolver.HostBusyError{}}, asked: []string{commit}, err: resolver.ErrFetchFailed},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			host := &rawFiles{at: tc.at}

			err := tc.resolve(manifold.Found(host))

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.asked, host.asked)
		})
	}
}

type rawHost struct {
	hosts.Host
	url string
}

func (h rawHost) RawFileURL(
	_ domain.Namespace,
	ref string,
	file string,
) (string, error) {
	return h.url + "/" + ref + "/" + file, nil
}

func TestResolveFoundArrow_AnArrowInsideACollection(
	t *testing.T,
) {
	files := map[string]string{
		"/v1/ARROW.md":       string(mocks.ReleaseManifest("the repository's own")),
		"/v1/COLLECTION.md":  collectionWithOneTool,
		"/v1/tools/inner.md": string(mocks.ReleaseManifest("the tool")),
	}
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		content, isThere := files[r.URL.Path]
		if !isThere {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write([]byte(content))
	}))
	t.Cleanup(server.Close)
	lookup := func(
		domain.Namespace,
	) (hosts.Host, bool) {
		return rawHost{url: server.URL}, true
	}

	arrow, _, filename, err := manifold.New(time.Minute, lookup, time.Hour).
		ResolveFoundArrow(context.Background(), "github.com/u/tools/inner@v1")

	require.NoError(t, err)
	assert.Equal(t, "the tool", arrow.Name)
	assert.Equal(t, "tools/inner.md", filename)
}

const collectionWithOneTool = `schema: "collection@v0"
metadata:
  name: "tools"
  description: "one tool"
  maintainers: ["test"]
arrows:
  - path: "tools/inner"
`
