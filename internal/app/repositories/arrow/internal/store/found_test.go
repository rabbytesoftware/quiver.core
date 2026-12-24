package store_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type rawFilesOf struct {
	manifold.Manifold
}

func (r rawFilesOf) ResolveFoundArrow(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	return r.ResolveArrow(ctx, ns)
}

func storeOver(
	t *testing.T,
	m manifold.Manifold,
) store.Store {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	s, err := store.New(db, &mocks.Vault{GetArrowErr: vault.ErrNotCached}, m)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	return s
}

func TestResolveFoundManifest(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		selector string
		want     string
	}{
		{name: "the default channel", want: "release v2.0.0"},
		{name: "a constraint", selector: "v1.*", want: "release v1.3.0"},
		{name: "a release", selector: "v1.2.0", want: "release v1.2.0"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := storeOver(t, rawFilesOf{Manifold: cloneOnlyHost().Manifold()})

			arrow, err := s.ResolveFoundManifest(context.Background(), cloneOnlyBare.WithRef(tc.selector))

			require.NoError(t, err)
			assert.Equal(t, tc.want, arrow.Name)
		})
	}
}

func TestResolveFoundManifest_NeverClones(
	t *testing.T,
) {
	for _, selector := range []string{"", "v1.*", "v1.2.0"} {
		t.Run("at "+selector, func(
			t *testing.T,
		) {
			host := cloneOnlyHost()

			_, err := storeOver(t, host.Manifold()).ResolveFoundManifest(context.Background(), cloneOnlyBare.WithRef(selector))

			require.ErrorIs(t, err, apperrors.ErrFetchFailed)
			assert.Empty(t, host.Requests())
		})
	}
}

func TestResolveFoundManifest_WithoutAHost(
	t *testing.T,
) {
	_, err := storeOver(t, nil).ResolveFoundManifest(context.Background(), cloneOnlyBare.WithRef("v1.2.0"))

	assert.Error(t, err)
}
