package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
)

var tableOfEarlierBuilds = []string{
	"CREATE TABLE `graph_dep_edges` (`from_namespace` text,`from_version` text,`to_namespace` text," +
		"`to_version` text NOT NULL,`constraint` text NOT NULL,`dep_type` text NOT NULL," +
		"PRIMARY KEY (`from_namespace`,`from_version`,`to_namespace`))",
	"CREATE INDEX `idx_graph_dep_edges_to` ON `graph_dep_edges`(`to_namespace`,`to_version`)",
	"CREATE INDEX `idx_graph_dep_edges_from` ON `graph_dep_edges`(`from_namespace`,`from_version`)",
	"INSERT INTO `graph_dep_edges` VALUES ('github.com/u/game','stable','github.com/u/java','v17','v17','tool')",
	"INSERT INTO `graph_dep_edges` VALUES ('github.com/u/shop','stable','github.com/u/java','','','service')",
}

func rowsOfEarlierBuilds() []store.DepEdgeRow {
	return []store.DepEdgeRow{
		{
			FromNamespace: "github.com/u/game",
			FromVersion:   "stable",
			ToNamespace:   "github.com/u/java",
			ToVersion:     "v17",
			Constraint:    "v17",
			DepType:       "tool",
		},
		{
			FromNamespace: "github.com/u/shop",
			FromVersion:   "stable",
			ToNamespace:   "github.com/u/java",
			DepType:       "service",
		},
	}
}

func openFile(
	t *testing.T,
	path string,
) *gorm.DB {
	t.Helper()
	db, err := adapterSQLite.OpenDB(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapterSQLite.CloseDB(db) })
	return db
}

func earlierDatabase(
	t *testing.T,
	statements []string,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.db")
	db := openFile(t, path)
	for _, statement := range statements {
		require.NoError(t, db.Exec(statement).Error)
	}
	require.NoError(t, adapterSQLite.CloseDB(db))
	return path
}

func secondVersion() []store.DepEdgeRow {
	game := rowsOfEarlierBuilds()[0]
	next := game
	next.ToVersion = "v21"
	next.Constraint = "v21"
	return []store.DepEdgeRow{game, next}
}

func TestNewDepEdgeStore_DatabaseOfAnEarlierBuild(
	t *testing.T,
) {
	tests := []struct {
		name       string
		statements []string
		want       []store.DepEdgeRow
	}{
		{name: "with rows", statements: tableOfEarlierBuilds, want: rowsOfEarlierBuilds()},
		{name: "without rows", statements: tableOfEarlierBuilds[:3], want: []store.DepEdgeRow{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			path := earlierDatabase(t, tt.statements)

			edges, err := store.NewDepEdgeStore(openFile(t, path))
			require.NoError(t, err)
			kept, err := edges.EdgesToBare(ctx, "github.com/u/java")
			require.NoError(t, err)
			require.ElementsMatch(t, tt.want, kept)

			require.NoError(t, edges.Save(ctx, "github.com/u/game", "stable", secondVersion()))
			reopened, err := store.NewDepEdgeStore(openFile(t, path))
			require.NoError(t, err)
			got, err := edgesTo(ctx, reopened, "github.com/u/java", "v21")
			require.NoError(t, err)
			assert.Equal(t, secondVersion()[1:], got)
		})
	}
}

func requiredColumns(
	t *testing.T,
	db *gorm.DB,
) []string {
	t.Helper()
	columns, err := db.Migrator().ColumnTypes(&store.DepEdgeRow{})
	require.NoError(t, err)
	required := make([]string, 0, len(columns))
	for _, column := range columns {
		if nullable, known := column.Nullable(); known && !nullable {
			required = append(required, column.Name())
		}
	}
	return required
}

func TestNewDepEdgeStore_ColumnsThatAreNeverEmpty(
	t *testing.T,
) {
	tests := []struct {
		name       string
		statements []string
	}{
		{name: "a new database"},
		{name: "a database of an earlier build", statements: tableOfEarlierBuilds},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openFile(t, earlierDatabase(t, tt.statements))

			_, err := store.NewDepEdgeStore(db)

			require.NoError(t, err)
			assert.ElementsMatch(t, []string{"to_version", "constraint", "dep_type"}, requiredColumns(t, db))
		})
	}
}

func TestNewDepEdgeStore_StoppedWhileRebuilding_KeepsTheRows(
	t *testing.T,
) {
	stopped := errors.New("stopped")
	path := earlierDatabase(t, tableOfEarlierBuilds)
	failing := openFile(t, path)
	require.NoError(t, failing.Callback().Create().Before("gorm:create").Register("stop", func(tx *gorm.DB) {
		_ = tx.AddError(stopped)
	}))

	_, err := store.NewDepEdgeStore(failing)
	require.ErrorIs(t, err, stopped)
	require.NoError(t, adapterSQLite.CloseDB(failing))

	edges, err := store.NewDepEdgeStore(openFile(t, path))
	require.NoError(t, err)
	got, err := edges.EdgesToBare(context.Background(), "github.com/u/java")
	require.NoError(t, err)
	assert.ElementsMatch(t, rowsOfEarlierBuilds(), got)
}

func failOn(
	statement string,
	failure error,
) func(tx *gorm.DB) {
	return func(tx *gorm.DB) {
		if strings.HasPrefix(tx.Statement.SQL.String(), statement) {
			_ = tx.AddError(failure)
		}
	}
}

func TestNewDepEdgeStore_RebuildFails_KeepsTheRows(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name    string
		arrange func(db *gorm.DB) error
	}{
		{name: "the rows can't be read", arrange: func(db *gorm.DB) error {
			return db.Callback().Query().Before("gorm:query").Register("fail", failOn("", broken))
		}},
		{name: "the old table can't go", arrange: func(db *gorm.DB) error {
			return db.Callback().Raw().Before("gorm:raw").Register("fail", failOn("DROP TABLE", broken))
		}},
		{name: "the new table can't be made", arrange: func(db *gorm.DB) error {
			return db.Callback().Raw().Before("gorm:raw").Register("fail", failOn("CREATE TABLE", broken))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := earlierDatabase(t, tableOfEarlierBuilds)
			failing := openFile(t, path)
			require.NoError(t, tt.arrange(failing))

			_, err := store.NewDepEdgeStore(failing)
			require.ErrorIs(t, err, broken)
			require.NoError(t, adapterSQLite.CloseDB(failing))

			edges, err := store.NewDepEdgeStore(openFile(t, path))
			require.NoError(t, err)
			got, err := edges.EdgesToBare(context.Background(), "github.com/u/java")
			require.NoError(t, err)
			assert.ElementsMatch(t, rowsOfEarlierBuilds(), got)
		})
	}
}
