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

func TestBrowse_HostThatAsksToWait_IsNotAskedForTheRest(
	t *testing.T,
) {
	refused := fmt.Errorf("raw: %w", &manifoldresolver.HostBusyError{RetryAfter: time.Minute})
	testCases := []struct {
		name        string
		found       []string
		snapshotErr error
		resolveErr  error
		searchErr   error
		wantWaits   map[string]time.Duration
		wantAsked   int
		wantSkipped int
	}{
		{name: "for manifests", found: []string{"a", "b", "c"}, resolveErr: refused, wantWaits: map[string]time.Duration{"github.com": time.Minute}, wantAsked: 1, wantSkipped: 3},
		{name: "for refs", found: []string{"a", "b", "c"}, snapshotErr: refused, resolveErr: errors.New("nobody asks for a manifest"), wantWaits: map[string]time.Duration{"github.com": time.Minute}, wantSkipped: 3},
		{name: "for searches", resolveErr: errors.New("nothing was found to ask for"), searchErr: &provider.RateLimitedError{Host: "github.com", RetryAfter: time.Hour}, wantWaits: map[string]time.Duration{"github.com": time.Hour}},
		{name: "another failure stops nobody", found: []string{"a", "b", "c"}, resolveErr: manifoldresolver.ErrFetchFailed, wantWaits: map[string]time.Duration{}, wantAsked: 3, wantSkipped: 3},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			p := browseProvider(tc.found...)
			p.unmarkedErr = tc.searchErr
			m := &stubManifold{snapshotErr: tc.snapshotErr, resolve: failsWith(tc.resolveErr)}
			d := newDiscovery(t, []provider.Provider{p}, m, newVault(t), neverKnown, oneAtATime)

			outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
				Sources: []discovery.BrowseSource{browseSource("github")},
				Budget:  5,
			}, ignore)

			require.NoError(t, err)
			assert.Equal(t, tc.wantWaits, outcome.Waits)
			assert.Len(t, m.requests(), tc.wantAsked)
			assert.Equal(t, tc.wantSkipped, outcome.Skipped)
		})
	}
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
