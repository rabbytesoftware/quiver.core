package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

func TestResolveManifest_SelectorIdentityFallsBackToItsTarget(
	t *testing.T,
) {
	fetchErr := manifoldresolver.ErrNotFound

	testCases := []struct {
		name        string
		ns          domain.Namespace
		snapErr     error
		wantErr     error
		wantFetched []commitFetch
	}{
		{
			name:        "constraint reads its highest match",
			ns:          selectorBare.WithRef("v1.*"),
			wantFetched: []commitFetch{{ns: selectorBare.WithRef("v1.*"), ref: "v1.3.0", commit: "c130"}},
		},
		{
			name:        "channel reads its latest member",
			ns:          selectorBare.WithRef("stable"),
			wantFetched: []commitFetch{{ns: selectorBare.WithRef("stable"), ref: "v2.0.0", commit: "c200"}},
		},
		{
			name:    "an unresolvable selector reports the original failure",
			ns:      selectorBare.WithRef("v9.*"),
			wantErr: apperrors.ErrNotFound,
		},
		{
			name:    "a failed snapshot reports the original failure",
			ns:      selectorBare.WithRef("v1.*"),
			snapErr: errors.New("remote down"),
			wantErr: apperrors.ErrNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var fetched []commitFetch
			m := selectorManifold(selectorSnapshot(), &fetched)
			m.SnapshotErr = tc.snapErr
			m.ResolveArrowErr = fetchErr

			arrow, err := newTestReaderWithVaultManifold(t, nil, m).ResolveManifest(context.Background(), tc.ns)

			assert.Equal(t, tc.wantFetched, fetched)
			requireReadAs(t, tc.ns, tc.wantErr, arrow, err)
		})
	}
}

func requireReadAs(
	t *testing.T,
	ns domain.Namespace,
	wantErr error,
	arrow *domain.Arrow,
	err error,
) {
	t.Helper()
	if wantErr != nil {
		require.ErrorIs(t, err, wantErr)
		return
	}
	require.NoError(t, err)
	assert.Equal(t, ns, arrow.Namespace)
	assert.Equal(t, "crowbar", arrow.Name)
}
