package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
)

func newTestStore(t *testing.T) store.DepEdgeStore {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	es, err := store.NewDepEdgeStore(db)
	require.NoError(t, err)
	return es
}

func TestNewDepEdgeStore_NilDB(
	t *testing.T,
) {
	_, err := store.NewDepEdgeStore(nil)
	require.Error(t, err)
}

func TestSave_KeepsTheRows(
	t *testing.T,
) {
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

	found, err := edgesTo(context.Background(), s, "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "github.com/user/pkg", found[0].FromNamespace)
}

func TestSave_ReplacesExistingRows(
	t *testing.T,
) {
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

	old, err := edgesTo(context.Background(), s, "github.com/user/dep-old", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, old)

	newDep, err := edgesTo(context.Background(), s, "github.com/user/dep-new", "v1.0.0")
	require.NoError(t, err)
	assert.Len(t, newDep, 1)
}

func TestSave_EmptyRows_ClearsExisting(
	t *testing.T,
) {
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

	found, err := edgesTo(context.Background(), s, "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestDeleteFrom(
	t *testing.T,
) {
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

	found, err := edgesTo(context.Background(), s, "github.com/user/dep", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestEdgesToBare(
	t *testing.T,
) {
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

	found, err := s.EdgesToBare(context.Background(), "github.com/user/dep")
	require.NoError(t, err)
	assert.Len(t, found, 2)
}

func TestDeleteTo(
	t *testing.T,
) {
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

	found, err := edgesTo(context.Background(), s, "github.com/user/shared", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestDeleteTo_LeavesOtherRefsOfTheSameNamespace(
	t *testing.T,
) {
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

	gone, err := edgesTo(context.Background(), s, "github.com/user/shared", "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, gone)

	kept, err := edgesTo(context.Background(), s, "github.com/user/shared", "v2.0.0")
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "github.com/user/c", kept[0].FromNamespace)
}

func TestNewDepEdgeStore_ClosedDB_Error(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = store.NewDepEdgeStore(db)
	require.Error(t, err)
}

func TestSave_ClosedDB_Error(
	t *testing.T,
) {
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

func TestSave_WhatIsSavedAlready_WritesNothing(
	t *testing.T,
) {
	ctx := context.Background()
	db := openFile(t, filepath.Join(t.TempDir(), "store.db"))
	edges, err := store.NewDepEdgeStore(db)
	require.NoError(t, err)
	require.NoError(t, edges.Save(ctx, "github.com/u/game", "stable", secondVersion()))
	writes := 0
	require.NoError(t, db.Callback().Delete().Before("gorm:delete").Register("count", func(*gorm.DB) { writes++ }))

	require.NoError(t, edges.Save(ctx, "github.com/u/game", "stable", secondVersion()))
	require.Zero(t, writes)
	require.NoError(t, edges.Save(ctx, "github.com/u/game", "stable", secondVersion()[1:]))

	got, err := edges.EdgesToBare(ctx, "github.com/u/java")
	require.NoError(t, err)
	assert.Equal(t, secondVersion()[1:], got)
	assert.Equal(t, 1, writes)
}

func TestSave_Failures_KeepWhatWasSaved(
	t *testing.T,
) {
	broken := errors.New("disk full")
	fail := func(tx *gorm.DB) { _ = tx.AddError(broken) }
	tests := []struct {
		name    string
		arrange func(db *gorm.DB) error
		restore func(db *gorm.DB) error
	}{
		{
			name:    "the saved rows can't be read",
			arrange: func(db *gorm.DB) error { return db.Callback().Query().Before("gorm:query").Register("fail", fail) },
			restore: func(db *gorm.DB) error { return db.Callback().Query().Remove("fail") },
		},
		{
			name:    "the saved rows can't be deleted",
			arrange: func(db *gorm.DB) error { return db.Callback().Delete().Before("gorm:delete").Register("fail", fail) },
			restore: func(db *gorm.DB) error { return db.Callback().Delete().Remove("fail") },
		},
		{
			name:    "the new rows can't be written",
			arrange: func(db *gorm.DB) error { return db.Callback().Create().Before("gorm:create").Register("fail", fail) },
			restore: func(db *gorm.DB) error { return db.Callback().Create().Remove("fail") },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			db := openFile(t, filepath.Join(t.TempDir(), "store.db"))
			edges, err := store.NewDepEdgeStore(db)
			require.NoError(t, err)
			require.NoError(t, edges.Save(ctx, "github.com/u/game", "stable", secondVersion()))
			require.NoError(t, tt.arrange(db))

			require.ErrorIs(t, edges.Save(ctx, "github.com/u/game", "stable", secondVersion()[1:]), broken)

			require.NoError(t, tt.restore(db))
			got, err := edges.EdgesToBare(ctx, "github.com/u/java")
			require.NoError(t, err)
			assert.ElementsMatch(t, secondVersion(), got)
		})
	}
}

func edgesTo(
	ctx context.Context,
	edges store.DepEdgeStore,
	namespace string,
	version string,
) ([]store.DepEdgeRow, error) {
	rows, err := edges.EdgesToBare(ctx, namespace)
	return slices.DeleteFunc(rows, func(row store.DepEdgeRow) bool { return row.ToVersion != version }), err
}
