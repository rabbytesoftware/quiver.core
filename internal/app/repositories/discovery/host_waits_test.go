package discovery_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

func TestBrowse_HostThatAsksToWait_IsLeftAloneUntilThen(
	t *testing.T,
) {
	const wait = time.Hour
	refused := fmt.Errorf("raw: %w", &manifoldresolver.HostBusyError{RetryAfter: wait})
	limited := &provider.RateLimitedError{Host: "github.com", RetryAfter: wait}
	type asked struct {
		manifests int
		searches  int
		isBusy    bool
	}
	testCases := []struct {
		name        string
		snapshotErr error
		resolveErr  error
		searchErr   error
		want        asked
	}{
		{name: "for manifests", resolveErr: refused, want: asked{manifests: 1, searches: 2, isBusy: true}},
		{name: "for refs", snapshotErr: refused, resolveErr: errors.New("nobody asks for a manifest"), want: asked{searches: 2, isBusy: true}},
		{name: "for searches", searchErr: limited, resolveErr: errors.New("another host says no"), want: asked{manifests: 3, searches: 1, isBusy: true}},
		{name: "for no time it names", resolveErr: &manifoldresolver.HostBusyError{}, want: asked{manifests: 1, searches: 2, isBusy: true}},
		{name: "another failure stops nobody", resolveErr: manifoldresolver.ErrFetchFailed, want: asked{manifests: 6, searches: 2}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			p := browseProvider("a", "b", "c")
			p.unmarkedErr, p.queries = tc.searchErr, make(chan provider.SearchRequest, 2)
			m := &stubManifold{snapshotErr: tc.snapshotErr, resolve: failsWith(tc.resolveErr)}
			d := newDiscovery(t, []provider.Provider{p}, m, newVault(t), neverKnown, oneAtATime)

			isBusy := browseTwice(t, d)

			assert.Equal(t, tc.want, asked{manifests: len(m.requests()), searches: len(p.queries), isBusy: isBusy})
		})
	}
}

func browseTwice(
	t *testing.T,
	d discovery.Discovery,
) (isBusy bool) {
	t.Helper()
	request := discovery.BrowseRequest{Sources: []discovery.BrowseSource{browseSource("github")}, Budget: 5}
	for range 2 {
		outcome, err := d.Browse(context.Background(), request, ignore)
		require.NoError(t, err)
		isBusy = outcome.IsBusy
	}
	return isBusy
}

func TestBrowse_SearchThatIsNotAsked_SaysHowLongToWait(
	t *testing.T,
) {
	p := browseProvider()
	p.unmarkedErr = &provider.RateLimitedError{Host: "github.com", RetryAfter: time.Hour}
	d := newDiscovery(t, []provider.Provider{p}, &stubManifold{}, newVault(t), neverKnown, oneAtATime)
	request := discovery.BrowseRequest{Sources: []discovery.BrowseSource{browseSource("github")}, Budget: 5}
	_, err := d.Browse(context.Background(), request, ignore)
	require.NoError(t, err)

	outcome, err := d.Browse(context.Background(), request, ignore)

	require.NoError(t, err)
	require.Len(t, outcome.Providers, 1)
	assert.Equal(t, discovery.ReasonRateLimited, outcome.Providers[0].Reason)
	assert.InDelta(t, time.Hour, outcome.Providers[0].RetryAfter, float64(time.Minute))
}

func failsWith(
	err error,
) func(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, []byte, string, error) {
		return nil, nil, "", err
	}
}

func ignore(
	_ discovery.Result,
) {
}

func popularOn(
	host string,
	branch string,
	repositories int,
) []provider.Candidate {
	found := make([]provider.Candidate, repositories)
	for i := range found {
		ns := domain.Namespace(fmt.Sprintf("%s/popular/repo-%d", host, i))
		found[i] = provider.Candidate{Namespace: ns, DefaultBranch: branch}
	}
	return found
}
