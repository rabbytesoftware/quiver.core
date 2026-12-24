package vault

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	stableRow  = domain.Namespace("github.com/u/r@stable")
	nightlyRow = domain.Namespace("github.com/u/r@nightly")
	betaRow    = domain.Namespace("github.com/u/r@beta")
	saveFile   = "world.sav"
)

func openVault(
	t *testing.T,
	namespacesPath string,
) Vault {
	t.Helper()
	v, err := New(t.TempDir(), namespacesPath, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	return v
}

func workDirWithSave(
	t *testing.T,
	v Vault,
	ns domain.Namespace,
) string {
	t.Helper()
	dir, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, saveFile), []byte(ns), 0o600))
	return dir
}

func requireSaveOf(
	t *testing.T,
	dir string,
	ns domain.Namespace,
) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, saveFile))
	require.NoError(t, err)
	require.Equal(t, ns.String(), string(got))
}

func writeFolderRecord(
	t *testing.T,
	namespacesPath string,
	content string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(namespacesPath, "folders.json"), []byte(content), 0o600))
}

func readFolderRecord(
	t *testing.T,
	namespacesPath string,
) string {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(namespacesPath, "folders.json"))
	require.NoError(t, err)
	return string(got)
}

func makeFolders(
	t *testing.T,
	parent string,
	names []string,
) {
	t.Helper()
	for _, name := range names {
		require.NoError(t, os.MkdirAll(filepath.Join(parent, name), 0o700))
	}
}

func TestWorkDir_UsualNameTaken(
	t *testing.T,
) {
	tests := []struct {
		name     string
		record   string
		onDisk   []string
		row      domain.Namespace
		wantName string
	}{
		{
			name:     "nothing recorded",
			record:   `{}`,
			row:      stableRow,
			wantName: "r@stable",
		},
		{
			name:     "a row in the folder of another",
			record:   `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`,
			onDisk:   []string{"r@stable"},
			row:      nightlyRow,
			wantName: "r@stable",
		},
		{
			name:     "the first free name",
			record:   `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`,
			onDisk:   []string{"r@stable"},
			row:      stableRow,
			wantName: "r@stable~2",
		},
		{
			name:     "a taken folder that is not on disk",
			record:   `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`,
			row:      stableRow,
			wantName: "r@stable~2",
		},
		{
			name: "free names that others took",
			record: `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"},
				"github.com/u/r@beta": {"folder": "github.com/u/r@stable~2"}}`,
			onDisk:   []string{"r@stable", "r@stable~3"},
			row:      stableRow,
			wantName: "r@stable~4",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			writeFolderRecord(t, nsDir, tt.record)
			makeFolders(t, filepath.Join(nsDir, "github.com", "u"), tt.onDisk)

			first, err := openVault(t, nsDir).WorkDir(context.Background(), tt.row)
			require.NoError(t, err)
			again, err := openVault(t, nsDir).WorkDir(context.Background(), tt.row)
			require.NoError(t, err)

			want := filepath.Join(nsDir, "github.com", "u", tt.wantName)
			assert.Equal(t, []string{want, want}, []string{first, again})
		})
	}
}

func TestVault_UnreadableFolderRecord_HandsOutAndDeletesNothing(
	t *testing.T,
) {
	tests := []struct {
		name   string
		record string
	}{
		{name: "cut short", record: `{"github.com/u/r@nightly": {"fol`},
		{name: "empty", record: ``},
		{name: "a folder outside", record: `{"github.com/u/r@stable": {"folder": "../../elsewhere"}}`},
		{name: "a folder of another row outside", record: `{"github.com/u/r@beta": {"folder": "../../elsewhere"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			dir := workDirWithSave(t, v, stableRow)
			writeFolderRecord(t, nsDir, tt.record)

			_, workDirErr := v.WorkDir(ctx, stableRow)
			require.Error(t, workDirErr)
			require.Error(t, v.PutArrow(ctx, stableRow, testManifest))
			require.Error(t, v.Rehome(ctx, stableRow, nightlyRow))
			require.Error(t, v.DeleteWorkDir(ctx, stableRow))
			_, collectionErr := v.PutCollection(ctx, stableRow, &domain.Collection{Namespace: stableRow})
			require.Error(t, collectionErr)

			requireSaveOf(t, dir, stableRow)
			assert.Equal(t, tt.record, readFolderRecord(t, nsDir))
		})
	}
}

func TestWorkDir_FreeNameThatCannotBeRecorded_IsNotHandedOut(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow))
	require.NoError(t, os.MkdirAll(filepath.Join(nsDir, "folders.json.tmp"), 0o700))

	_, err := v.WorkDir(context.Background(), stableRow)

	require.Error(t, err)
	assert.NoDirExists(t, filepath.Join(nsDir, "github.com", "u", "r@stable~2"))
}

func TestWorkDir_FreeNameThatCannotBeLookedUp_EndsWithAnError(
	t *testing.T,
) {
	if goruntime.GOOS == "windows" {
		t.Skip("windows reports a file in the way as a missing folder")
	}
	nsDir := t.TempDir()
	writeFolderRecord(t, nsDir, `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`)
	require.NoError(t, os.WriteFile(filepath.Join(nsDir, "github.com"), nil, 0o600))

	_, err := openVault(t, nsDir).WorkDir(context.Background(), stableRow)

	assert.ErrorContains(t, err, "look for a free folder name")
}

func TestWorkDir_FolderOfAnotherSpelling(
	t *testing.T,
) {
	nsDir := t.TempDir()
	sameFolder := caseInsensitive(t, nsDir)
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow))

	other, err := v.WorkDir(context.Background(), "github.com/U/r@stable")
	require.NoError(t, err)

	want := map[bool]string{true: "r@stable~2", false: "r@stable"}[sameFolder]
	assert.Equal(t, filepath.Join(nsDir, "github.com", "U", want), other)
	assert.NoFileExists(t, filepath.Join(other, saveFile))
}

func TestWorkDir_LegacyFolderOfAnother_IsNotTakenOver(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	row := domain.Namespace("github.com/u/r@release/1.0")
	legacy := filepath.Join(nsDir, "github.com", "u", "r@release", "1.0")
	require.NoError(t, os.MkdirAll(legacy, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(legacy, saveFile), []byte(row), 0o600))
	require.NoError(t, v.Rehome(context.Background(), row, nightlyRow))

	moved, err := v.WorkDir(context.Background(), nightlyRow)
	require.NoError(t, err)
	added, err := v.WorkDir(context.Background(), row)
	require.NoError(t, err)

	assert.Equal(t, legacy, moved)
	assert.NotEqual(t, legacy, added)
	requireSaveOf(t, legacy, row)
}
