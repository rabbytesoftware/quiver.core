package store_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const parentBare = domain.Namespace("github.com/char2cs/crowbar")

func holding(
	t *testing.T,
	held ...domain.Namespace,
) vault.Vault {
	t.Helper()
	v := realVault(t)
	for _, ns := range held {
		require.NoError(t, v.PutArrow(t.Context(), ns, vault.ManifestFile{Content: []byte("raw"), Filename: "arrow.yaml"}))
	}
	return v
}

func TestParentVersions(
	t *testing.T,
) {
	stable := domain.Arrow{Namespace: parentBare + "@stable", ArrowMeta: domain.ArrowMeta{Name: "Catalogued"}}
	testCases := []struct {
		name string
		rows []domain.Arrow
		held []domain.Namespace
		want []domain.Arrow
	}{
		{name: "the library comes first", rows: []domain.Arrow{stable}, held: []domain.Namespace{parentBare + "@v2"}, want: []domain.Arrow{stable}},
		{
			name: "what was seen before",
			held: []domain.Namespace{parentBare + "@v2"},
			want: []domain.Arrow{{Namespace: parentBare + "@v2", ArrowMeta: domain.ArrowMeta{Name: "crowbar"}}},
		},
		{name: "nowhere"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := openHeld(t, holding(t, tc.held...), parsing(&mocks.Manifold{}))
			projectAll(t, r, tc.rows)

			got, err := r.ParentVersions(t.Context(), parentBare)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func projectAll(
	t *testing.T,
	r store.Store,
	rows []domain.Arrow,
) {
	t.Helper()
	for _, row := range rows {
		require.NoError(t, r.Project(t.Context(), row))
	}
}

func TestHeldManifest(
	t *testing.T,
) {
	r := openHeld(t, holding(t, parentBare+"@v2"), parsing(&mocks.Manifold{}))

	got, held := r.HeldManifest(t.Context(), parentBare+"@v2")
	assert.True(t, held)
	assert.Equal(t, &domain.Arrow{Namespace: parentBare + "@v2", ArrowMeta: domain.ArrowMeta{Name: "crowbar"}}, got)

	_, held = r.HeldManifest(t.Context(), parentBare+"@v3")
	assert.False(t, held)
}

func TestHeldManifest_NoVault_HoldsNothing(
	t *testing.T,
) {
	r := openHeld(t, nil, &mocks.Manifold{})

	_, held := r.HeldManifest(t.Context(), parentBare+"@v2")

	assert.False(t, held)
}
