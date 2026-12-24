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
	require.NoError(t, os.MkdirAll(held, 0o700))
	file, err := os.Create(filepath.Join(held, "open"))
	require.NoError(t, err)
	require.NoError(t, os.Chmod(held, 0o500))
	return func() {
		require.NoError(t, file.Close())
		require.NoError(t, os.Chmod(held, 0o700))
	}
}

func TestDeleteWorkDir_FilesThatCannotBeDeleted_KeepsTheRecord(
	t *testing.T,
) {
	if goruntime.GOOS != "windows" && os.Geteuid() == 0 {
		t.Skip("root deletes any file")
	}
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow))
	release := holdFile(t, dir)
	recorded := readFolderRecord(t, nsDir)

	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow))

	assert.Equal(t, recorded, readFolderRecord(t, nsDir))
	release()
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow))
	assert.NoDirExists(t, dir)
	assert.JSONEq(t, `{}`, readFolderRecord(t, nsDir))
}

func TestDeleteWorkDir_RecordThatCannotBeReplaced_SaysSo(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow))
	inTheWay := filepath.Join(nsDir, "folders.json.tmp")
	require.NoError(t, os.MkdirAll(inTheWay, 0o700))

	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow))

	require.NoError(t, os.Remove(inTheWay))
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow))
	assert.JSONEq(t, `{}`, readFolderRecord(t, nsDir))
}
