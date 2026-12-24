package readmodel_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	adapterSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/internal/readmodel"
)

func TestDiscard_UnusableHandle_DoesNotPanic(
	t *testing.T,
) {
	assert.NotPanics(t, func() { readmodel.Discard(&gormdb.DB{Config: &gormdb.Config{}}) })
}

func TestDiscard_Nil_IsANoOp(
	t *testing.T,
) {
	assert.NotPanics(t, func() { readmodel.Discard(nil) })
}

func TestClose(
	t *testing.T,
) {
	db, err := adapterSqlite.OpenDB(filepath.Join(t.TempDir(), "arrows.db"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)

	require.NoError(t, readmodel.Close(nil))
	require.NoError(t, readmodel.Close(db))
	assert.Error(t, sqlDB.PingContext(context.Background()))
	assert.Error(t, readmodel.Close(&gormdb.DB{Config: &gormdb.Config{}}))
}
