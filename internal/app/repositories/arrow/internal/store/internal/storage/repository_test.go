package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestFindRepository_FindsEveryArrowOfItAndNoOther(
	t *testing.T,
) {
	s := newTestStore(t)
	for _, ns := range []domain.Namespace{
		"github.com/u/r@stable", "github.com/u/r@nightly", "github.com/u/r/tool@v1",
		"github.com/u/r-extra@v1", "github.com/u/r.io@v1", "github.com/u/r0@v1", "github.com/u/r_@v1", "github.com/u/rr/tool@v1",
	} {
		require.NoError(t, s.SaveVersion(context.Background(), ns, domain.Arrow{Namespace: ns}))
	}

	got, err := s.FindRepository(context.Background(), "github.com/u/r")
	none, noneErr := s.FindRepository(context.Background(), "github.com/u/unknown")

	require.NoError(t, err)
	assert.Equal(t, []domain.Arrow{
		{Namespace: "github.com/u/r@nightly"}, {Namespace: "github.com/u/r@stable"}, {Namespace: "github.com/u/r/tool@v1"},
	}, got)
	require.NoError(t, noneErr)
	assert.Empty(t, none)
}
