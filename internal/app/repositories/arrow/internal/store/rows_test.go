package store_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestListRepository_IsEveryArrowOfTheRepositoryNamed(
	t *testing.T,
) {
	r := newTestReader(t)
	for _, ns := range []domain.Namespace{"github.com/u/r@stable", "github.com/u/r/tool@v1", "github.com/u/other@v1"} {
		seedArrow(t, r, domain.Arrow{Namespace: ns})
	}

	rows, err := r.ListRepository(context.Background(), "github.com/u/r/tool@v1")

	require.NoError(t, err)
	assert.Equal(t, []domain.Arrow{{Namespace: "github.com/u/r@stable"}, {Namespace: "github.com/u/r/tool@v1"}}, rows)
}

func TestListRepository_SaysWhenItCannotBeRead(
	t *testing.T,
) {
	r, db := newTestReaderWithRawDB(t)
	raw, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	_, err = r.ListRepository(context.Background(), "github.com/u/r")

	require.Error(t, err)
}
