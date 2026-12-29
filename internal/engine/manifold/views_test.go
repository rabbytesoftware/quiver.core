package manifold_test

import (
	"context"
	"errors"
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

type repository struct {
	resolver.Resolver
	at    map[string]error
	refs  error
	asked []string
}

func (r *repository) ResolveArrow(
	_ context.Context,
	ns domain.Namespace,
) ([]byte, string, error) {
	r.asked = append(r.asked, ns.Ref())
	if err := r.at[ns.Ref()]; err != nil {
		return nil, "", err
	}
	return mocks.ReleaseManifest("a release"), "ARROW.md", nil
}

func (r *repository) RawFilesOnly() resolver.Resolver {
	return r.Resolver
}

func (r *repository) Refs(
	context.Context,
	domain.Namespace,
) (domain.RefSnapshot, error) {
	r.asked = append(r.asked, "refs")
	return domain.RefSnapshot{}, r.refs
}

const (
	followed = domain.Namespace("github.com/u/r@stable")
	commit   = "9dd0b18"
	release  = "v1.0.0"
)

func asNamed(
	m manifold.ArrowReader,
) error {
	_, _, _, err := m.ResolveArrow(context.Background(), followed)
	return err
}

func atCommit(
	m manifold.ArrowReader,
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
			m manifold.ArrowReader,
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
			rawFiles, clones := &repository{at: tc.at}, &repository{}
			clones.Resolver = rawFiles

			err := tc.resolve(manifold.NewWithResolvers(clones, clones, nil).Found())

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.asked, rawFiles.asked)
			assert.Empty(t, clones.asked)
		})
	}
}

func TestPatient_ABusyAnswerHoldsNobodyElse(
	t *testing.T,
) {
	rawFiles, named := &repository{}, &repository{refs: &resolver.HostBusyError{RetryAfter: time.Hour}}
	named.Resolver = rawFiles
	m := manifold.NewWithResolvers(named, named, nil)
	_, refused := m.Patient().Snapshot(context.Background(), followed)
	require.ErrorIs(t, refused, resolver.ErrFetchFailed)
	named.refs = nil

	_, fresh := m.FreshSnapshot(context.Background(), followed)
	_, _, _, found := m.ResolveFoundArrow(context.Background(), followed)
	_, _, _, still := m.Patient().ResolveFoundArrow(context.Background(), followed)

	require.NoError(t, errors.Join(fresh, asNamed(m), atCommit(m), found))
	require.ErrorIs(t, still, resolver.ErrFetchFailed)
	require.Error(t, m.Patient().StillAsked(followed))
	assert.Equal(t, []string{"refs", "refs", "stable", commit}, named.asked)
	assert.Equal(t, []string{"stable"}, rawFiles.asked)
}

func TestPatient_ABusyAnswerToAnotherIsNotItsOwn(
	t *testing.T,
) {
	host := &repository{refs: &resolver.HostBusyError{RetryAfter: time.Hour}}
	m := manifold.NewWithResolvers(host, host, nil)

	_, err := m.FreshSnapshot(context.Background(), followed)

	require.ErrorIs(t, err, resolver.ErrFetchFailed)
	assert.NoError(t, m.Patient().StillAsked(followed))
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
