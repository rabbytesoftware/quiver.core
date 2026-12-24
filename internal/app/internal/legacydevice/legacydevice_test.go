package legacydevice_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	adapterSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/internal/legacydevice"
)

const fileName = "device_store.db"

func TestOpen_AbsentFile_ReturnsNil(
	t *testing.T,
) {
	db, err := legacydevice.Open(t.TempDir())
	require.NoError(t, err)
	assert.Nil(t, db)
}

func TestOpen_UnstatablePath_ReturnsError(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("windows reports a path under a file as not found")
	}
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	_, err := legacydevice.Open(filepath.Join(blocker, "store"))
	require.Error(t, err)
}

func TestRetire(
	t *testing.T,
) {
	testCases := []struct {
		name         string
		withFile     bool
		wantMigrated bool
	}{
		{name: "no legacy database is a no-op"},
		{name: "legacy database is closed and set aside", withFile: true, wantMigrated: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			db := legacyDB(t, dir, tc.withFile)

			assert.Nil(t, legacydevice.Retire(db, dir))

			_, err := os.Stat(filepath.Join(dir, fileName+".migrated"))
			assert.Equal(t, tc.wantMigrated, err == nil)
		})
	}
}

func legacyDB(
	t *testing.T,
	dir string,
	present bool,
) *gormdb.DB {
	t.Helper()
	if !present {
		return nil
	}
	db, err := adapterSqlite.OpenDB(filepath.Join(dir, fileName))
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE t (id INTEGER)").Error)
	return db
}

func TestRetire_FileGone_StillReleasesTheHandle(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("windows cannot delete a file that is still open")
	}
	dir := t.TempDir()
	db, err := adapterSqlite.OpenDB(filepath.Join(dir, fileName))
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE t (id INTEGER)").Error)
	require.NoError(t, os.Remove(filepath.Join(dir, fileName)))

	assert.Nil(t, legacydevice.Retire(db, dir))
}

func TestOpen_FileTheDaemonOnceWrote_IsOpened(
	t *testing.T,
) {
	dir := t.TempDir()
	written, err := adapterSqlite.OpenDB(filepath.Join(dir, fileName))
	require.NoError(t, err)
	require.NoError(t, written.Exec("CREATE TABLE t (id INTEGER)").Error)
	require.NoError(t, adapterSqlite.CloseDB(written))

	db, err := legacydevice.Open(dir)

	require.NoError(t, err)
	require.NoError(t, db.Exec("SELECT id FROM t").Error)
	require.NoError(t, adapterSqlite.CloseDB(db))
}

func TestOpen_NotADatabase_ReturnsError(
	t *testing.T,
) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, fileName), 0o750))

	_, err := legacydevice.Open(dir)

	require.Error(t, err)
}

func TestRetire_UnusableHandle_IsLetGo(
	t *testing.T,
) {
	assert.Nil(t, legacydevice.Retire(&gormdb.DB{Config: &gormdb.Config{}}, t.TempDir()))
}
