package manifold_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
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
