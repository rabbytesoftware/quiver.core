package vault

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func holdFile(
	t *testing.T,
	dir string,
) (release func()) {
	t.Helper()
	held := filepath.Join(dir, "held")
	if goruntime.GOOS != "windows" && os.Geteuid() == 0 {
		t.Skip("root deletes any file")
	}
	require.NoError(t, os.MkdirAll(held, 0o700))
	file, err := os.Create(filepath.Join(held, "open"))
	require.NoError(t, err)
	require.NoError(t, os.Chmod(held, 0o500))
	return func() {
		require.NoError(t, file.Close())
		require.NoError(t, os.Chmod(held, 0o700))
	}
}

func TestDeleteWorkDir_FilesThatCannotBeDeleted_MarksTheRecord(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow))
	release := holdFile(t, dir)

	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow))

	assert.JSONEq(t,
		`{"version": 1, "folders": {"github.com/u/r@nightly": {"folder": "github.com/u/r@stable", "removing": true}}}`,
		readFolderRecord(t, nsDir),
	)
	release()
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow))
	assert.NoDirExists(t, dir)
	assert.JSONEq(t, `{"version": 1, "folders": {}}`, readFolderRecord(t, nsDir))
}

func TestDeleteWorkDir_RecordThatCannotBeReplaced_DeletesNothing(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow))
	release := blockRecord(t, nsDir)

	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow))

	requireSaveOf(t, dir, stableRow)
	release()
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow))
	assert.JSONEq(t, `{"version": 1, "folders": {}}`, readFolderRecord(t, nsDir))
}
