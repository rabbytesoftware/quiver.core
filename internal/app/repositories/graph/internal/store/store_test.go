package store_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func newTestStore(t *testing.T) store.DepEdgeStore {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	es, err := store.NewDepEdgeStore(db)
	require.NoError(t, err)
	return es
}

func TestNewDepEdgeStore_NilDB(t *testing.T) {
	_, err := store.NewDepEdgeStore(nil)
	require.Error(t, err)
}

func TestSave_AndFindByDependency(t *testing.T) {
	s := newTestStore(t)
	rows := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/pkg",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1.0.0",
			Constraint:    "^v1",
			DepType:       "tool",
		},
	}

	err := s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", rows)
	require.NoError(t, err)

	found, err := s.ByDependency(context.Background(), "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "github.com/user/pkg", found[0].FromNamespace)
}

func TestSave_ReplacesExistingRows(t *testing.T) {
	s := newTestStore(t)
	initial := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/pkg",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep-old",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", initial)
	require.NoError(t, err)

	updated := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/pkg",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep-new",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err = s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", updated)
	require.NoError(t, err)

	// Old dep should be gone
	old, err := s.ByDependency(context.Background(), "github.com/user/dep-old", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, old)

	// New dep should be present
	newDep, err := s.ByDependency(context.Background(), "github.com/user/dep-new", "v1.0.0")
	require.NoError(t, err)
	assert.Len(t, newDep, 1)
}

func TestSave_EmptyRows_ClearsExisting(t *testing.T) {
	s := newTestStore(t)
	rows := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/pkg",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", rows)
	require.NoError(t, err)

	err = s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", nil)
	require.NoError(t, err)

	found, err := s.ByDependency(context.Background(), "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestDeleteFrom(t *testing.T) {
	s := newTestStore(t)
	rows := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/pkg",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", rows)
	require.NoError(t, err)

	err = s.DeleteFrom(context.Background(), "github.com/user/pkg", "v1.0.0")
	require.NoError(t, err)

	found, err := s.ByDependency(context.Background(), "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestEdgesTo_ADependencyCountsForEveryVersion(t *testing.T) {
	s := newTestStore(t)
	rows := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/pkg",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
		{
			FromNamespace: "github.com/user/other",
			FromVersion:   "v2.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v2.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", rows[:1])
	require.NoError(t, err)
	err = s.Save(context.Background(), "github.com/user/other", "v2.0.0", rows[1:])
	require.NoError(t, err)

	found, err := s.EdgesTo(context.Background(), "github.com/user/dep", "v1")
	require.NoError(t, err)
	assert.Len(t, found, 2)
}

func TestHasAnyDependents_True(t *testing.T) {
	s := newTestStore(t)
	rows := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/parent",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/parent", "v1.0.0", rows)
	require.NoError(t, err)

	has, err := s.HasAnyDependents(context.Background(), "github.com/user/dep", "v9", "")
	require.NoError(t, err)
	assert.True(t, has)
}

func TestHasAnyDependents_False_WhenExcluded(t *testing.T) {
	s := newTestStore(t)
	rows := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/parent",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/parent", "v1.0.0", rows)
	require.NoError(t, err)

	// Exclude the only parent
	has, err := s.HasAnyDependents(context.Background(), "github.com/user/dep", "v9", "github.com/user/parent")
	require.NoError(t, err)
	assert.False(t, has)
}

func TestHasAnyDependents_False_NoRows(t *testing.T) {
	s := newTestStore(t)

	has, err := s.HasAnyDependents(context.Background(), "github.com/user/nobody", "v9", "")
	require.NoError(t, err)
	assert.False(t, has)
}

func TestByDependency_NoRows(t *testing.T) {
	s := newTestStore(t)

	found, err := s.ByDependency(context.Background(), "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestDeleteTo(t *testing.T) {
	s := newTestStore(t)

	edgesA := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/a",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/shared",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	edgesC := []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/c",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/shared",
			ToVersion:     "v1.0.0",
			Constraint:    "",
			DepType:       "tool",
		},
	}
	err := s.Save(context.Background(), "github.com/user/a", "v1.0.0", edgesA)
	require.NoError(t, err)
	err = s.Save(context.Background(), "github.com/user/c", "v1.0.0", edgesC)
	require.NoError(t, err)

	err = s.DeleteTo(context.Background(), "github.com/user/shared", "v1.0.0")
	require.NoError(t, err)

	found, err := s.ByDependency(context.Background(), "github.com/user/shared", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

// The ref is part of the key: a row names the ref it depends on, so deleting
// one ref's incoming edges must leave another ref's alone.
func TestDeleteTo_LeavesOtherRefsOfTheSameNamespace(t *testing.T) {
	s := newTestStore(t)

	require.NoError(t, s.Save(context.Background(), "github.com/user/a", "v1.0.0", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/a",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/shared",
			ToVersion:     "v1.0.0",
			DepType:       "tool",
		},
	}))
	require.NoError(t, s.Save(context.Background(), "github.com/user/c", "v1.0.0", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/c",
			FromVersion:   "v1.0.0",
			ToNamespace:   "github.com/user/shared",
			ToVersion:     "v2.0.0",
			DepType:       "tool",
		},
	}))

	require.NoError(t, s.DeleteTo(context.Background(), "github.com/user/shared", "v1.0.0"))

	gone, err := s.ByDependency(context.Background(), "github.com/user/shared", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, gone)

	kept, err := s.ByDependency(context.Background(), "github.com/user/shared", "v2.0.0")
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "github.com/user/c", kept[0].FromNamespace)
}

func TestNewDepEdgeStore_ClosedDB_Error(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = store.NewDepEdgeStore(db)
	require.Error(t, err)
}

func TestSave_ClosedDB_Error(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	s, storeErr := store.NewDepEdgeStore(db)
	require.NoError(t, storeErr)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	err = s.Save(context.Background(), "github.com/user/pkg", "v1.0.0", nil)
	require.Error(t, err)
}

func TestPlacements(
	t *testing.T,
) {
	const (
		extension = domain.Namespace("github.com/user/theme@stable")
		stable    = domain.Namespace("github.com/user/app@stable")
		nightly   = domain.Namespace("github.com/user/app@nightly")
	)
	ctx := context.Background()
	s := newTestStore(t)
	holds := func(parent domain.Namespace) bool {
		has, err := s.HasAnyDependents(ctx, parent.BareNamespace().String(), parent.Ref(), "")
		require.NoError(t, err)
		edges, err := s.EdgesTo(ctx, parent.BareNamespace().String(), parent.Ref())
		require.NoError(t, err)
		assert.Equal(t, has, len(edges) > 0)
		return has
	}

	_, isPlaced, err := s.ParentOf(ctx, extension)
	require.NoError(t, err)
	assert.False(t, isPlaced)

	require.NoError(t, s.PlaceExtension(ctx, extension, stable))
	assert.True(t, holds(stable))
	assert.False(t, holds(nightly), "an extension holds only the version it is in")

	require.NoError(t, s.PlaceExtension(ctx, extension, nightly))
	parent, isPlaced, err := s.ParentOf(ctx, extension)
	require.NoError(t, err)
	assert.True(t, isPlaced)
	assert.Equal(t, nightly, parent)
	assert.False(t, holds(stable))

	require.NoError(t, s.Save(ctx, "github.com/user/theme", "stable", []store.DepEdgeRow{{
		FromNamespace: "github.com/user/theme", FromVersion: "stable", ToNamespace: "github.com/user/tool", DepType: "tool",
	}}))
	assert.True(t, holds(nightly), "a new manifest leaves the extension where it is")

	require.NoError(t, s.ReleaseExtension(ctx, "github.com/user/theme@other"))
	assert.True(t, holds(nightly))
	require.NoError(t, s.ReleaseExtension(ctx, extension))
	assert.False(t, holds(nightly))
	assert.True(t, holds("github.com/user/tool@v1"), "its dependencies stay")
}
