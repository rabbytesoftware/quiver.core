package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestRehome_FolderKeepsItsPlaceAndName(
	t *testing.T,
) {
	tests := []struct {
		name string
		from domain.Namespace
		to   domain.Namespace
	}{
		{name: "another channel", from: stableRow, to: nightlyRow},
		{name: "a name that differs in case", from: "github.com/u/r@v1.0", to: "github.com/u/r@V1.0"},
		{name: "a name that differs in case, the other way", from: "github.com/u/r@V1.0", to: "github.com/u/r@v1.0"},
		{name: "a branch with a slash", from: stableRow, to: "github.com/u/r@release/1.0"},
		{name: "a name cut to fit", from: domain.Namespace("github.com/u/r@" + strings.Repeat("x", 200)), to: stableRow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			before := workDirWithSave(t, v, tt.from)

			require.NoError(t, v.Rehome(ctx, tt.from, tt.to, rowsOf()))

			after, err := openVault(t, nsDir).WorkDir(ctx, tt.to)
			require.NoError(t, err)
			assert.Equal(t, before, after)
			requireSaveOf(t, after, tt.from)
		})
	}
}

func TestRehome_WithAFileOpen(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	dir := workDirWithSave(t, v, stableRow)
	open, err := os.OpenFile(filepath.Join(dir, saveFile), os.O_RDWR, 0o600)
	require.NoError(t, err)
	defer func() { require.NoError(t, open.Close()) }()

	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	after, err := v.WorkDir(ctx, nightlyRow)
	require.NoError(t, err)
	assert.Equal(t, dir, after)
}

func TestRehome_FolderThatIsALinkToAnotherDrive(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	drive := t.TempDir()
	v := openVault(t, nsDir)
	dir := filepath.Join(nsDir, "github.com", "u", "r@stable")
	linkFolder(t, drive, dir)
	workDirWithSave(t, v, stableRow)

	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	after, err := v.WorkDir(ctx, nightlyRow)
	require.NoError(t, err)
	assert.Equal(t, dir, after)
	requireSaveOf(t, drive, stableRow)
}

func TestRehome_RemovingTheOldRowKeepsTheFiles(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	require.NoError(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))

	requireSaveOf(t, dir, stableRow)
}

func TestRehome_OldVersionAddedAgain_HasAFolderOfItsOwn(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	moved := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))
	require.NoError(t, v.PutArrow(ctx, stableRow, testManifest))

	added := workDirWithSave(t, openVault(t, nsDir), stableRow)

	assert.Equal(t, moved+"~2", added)
	require.NoError(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))
	assert.NoDirExists(t, added)
	requireSaveOf(t, moved, stableRow)

	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))
	assert.NoDirExists(t, moved)
	assert.Empty(t, recordedRows(t, nsDir))
}

func TestRehome_Undone(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	require.NoError(t, v.Rehome(ctx, nightlyRow, stableRow, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))

	back, err := openVault(t, nsDir).WorkDir(ctx, stableRow)
	require.NoError(t, err)
	assert.Equal(t, dir, back)
	requireSaveOf(t, dir, stableRow)
}

func TestRehome_SeveralSwitchesInARow(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	path := []domain.Namespace{stableRow, nightlyRow, betaRow, stableRow, nightlyRow}
	for i, to := range path[1:] {
		require.NoError(t, v.Rehome(ctx, path[i], to, rowsOf()))
		require.NoError(t, v.DeleteWorkDir(ctx, path[i], rowsOf()))
	}

	last, err := v.WorkDir(ctx, nightlyRow)

	require.NoError(t, err)
	assert.Equal(t, dir, last)
	requireSaveOf(t, dir, stableRow)
	assert.Equal(t,
		map[domain.Namespace]folderrecord.Entry{
			nightlyRow: {Folder: stableRow.String(), MovedFrom: stableRow},
		},
		recordedRows(t, nsDir),
	)
}

func TestRehome_CoreStopped(
	t *testing.T,
) {
	tests := []struct {
		name string
		stop func(
			t *testing.T,
			v Vault,
			nsDir string,
		)
	}{
		{
			name: "before anything was written",
			stop: func(*testing.T, Vault, string) {},
		},
		{
			name: "halfway through the new record",
			stop: func(t *testing.T, _ Vault, nsDir string) {
				half := []byte(`{"github.com/u/r@nightly": {"fold`)
				require.NoError(t, os.WriteFile(filepath.Join(nsDir, "folders.json.7.tmp"), half, 0o600))
			},
		},
		{
			name: "with the record replaced and the empty folder left",
			stop: func(t *testing.T, _ Vault, nsDir string) {
				writeFolderRecord(t, nsDir, `{"github.com/u/r@nightly":
					{"folder": "github.com/u/r@stable", "moved_from": "github.com/u/r@stable"}}`)
			},
		},
		{
			name: "after it was done",
			stop: func(t *testing.T, v Vault, _ string) {
				require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow, rowsOf()))
			},
		},
		{
			name: "after it was done and the old row's manifest was read again",
			stop: func(t *testing.T, v Vault, _ string) {
				require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow, rowsOf()))
				require.NoError(t, v.PutArrow(context.Background(), stableRow, testManifest))
			},
		},
		{
			name: "after the old row was removed",
			stop: func(t *testing.T, v Vault, _ string) {
				require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow, rowsOf()))
				require.NoError(t, v.DeleteWorkDir(context.Background(), stableRow, rowsOf()))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			dir := workDirWithSave(t, v, stableRow)
			require.NoError(t, v.PutArrow(ctx, nightlyRow, testManifest))
			tt.stop(t, v, nsDir)
			restarted := openVault(t, nsDir)

			require.NoError(t, restarted.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
			require.NoError(t, restarted.DeleteWorkDir(ctx, stableRow, rowsOf()))

			got, err := restarted.WorkDir(ctx, nightlyRow)
			require.NoError(t, err)
			assert.Equal(t, dir, got)
			requireSaveOf(t, dir, stableRow)
		})
	}
}

func TestRehome_NewNameKeepsFilesInARecordedFolder_TouchesNeither(
	t *testing.T,
) {
	tests := []struct {
		name string
		from domain.Namespace
	}{
		{name: "files it took over from the same row, which has new ones", from: stableRow},
		{name: "files it took over from another row", from: betaRow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			v := openVault(t, t.TempDir())
			workDirWithSave(t, v, stableRow)
			require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
			workDirWithSave(t, v, tt.from)
			before := dirsOf(t, v, tt.from, nightlyRow)

			err := v.Rehome(ctx, tt.from, nightlyRow, rowsOf())

			require.ErrorIs(t, err, ErrWorkDirTaken)
			assert.Equal(t, before, dirsOf(t, v, tt.from, nightlyRow))
			requireSaveOf(t, before[0], tt.from)
			requireSaveOf(t, before[1], stableRow)
		})
	}
}

func TestRehome_FilesARemovalLeftUnderTheNewName(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	left := workDirWithSave(t, v, nightlyRow)
	dir := workDirWithSave(t, v, stableRow)

	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	assert.Equal(t, []string{dir}, dirsOf(t, v, nightlyRow))
	requireSaveOf(t, left, nightlyRow)

	require.NoError(t, v.Rehome(ctx, nightlyRow, stableRow, rowsOf()))
	assert.Equal(t, []string{dir, left}, dirsOf(t, v, stableRow, nightlyRow))
}

func dirsOf(
	t *testing.T,
	v Vault,
	rows ...domain.Namespace,
) []string {
	t.Helper()
	dirs := make([]string, 0, len(rows))
	for _, row := range rows {
		dir, err := v.WorkDir(context.Background(), row)
		require.NoError(t, err)
		dirs = append(dirs, dir)
	}
	return dirs
}

func TestRehome_RecordThatCannotBeReplaced_ChangesNothing(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	empty, err := v.WorkDir(ctx, nightlyRow)
	require.NoError(t, err)
	release := blockRecord(t, nsDir)

	require.Error(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	assert.Equal(t, []string{dir, empty}, dirsOf(t, v, stableRow, nightlyRow))
	release()
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	requireSaveOf(t, dir, stableRow)
}

func TestRehome_FolderThatCannotBeRead_ChangesNothing(
	t *testing.T,
) {
	tests := []struct {
		name string
		row  domain.Namespace
	}{
		{name: "of the old name", row: stableRow},
		{name: "of the new name", row: nightlyRow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			path := filepath.Join(nsDir, filepath.FromSlash(tt.row.String()))
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte("not a folder"), 0o600))

			require.Error(t, v.Rehome(context.Background(), stableRow, nightlyRow, rowsOf()))

			assert.Empty(t, recordedRows(t, nsDir))
		})
	}
}

func TestRehome_FolderNotOnDisk_KeepsItsPlace(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)

	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	dir, err := v.WorkDir(ctx, nightlyRow)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(nsDir, "github.com", "u", "r@stable"), dir)
}

func TestRehome_EmptyFolderOfTheNewName(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	workDirWithSave(t, v, stableRow)
	empty, err := v.WorkDir(ctx, nightlyRow)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(empty, ".DS_Store"), nil, 0o600))

	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	assert.NoDirExists(t, empty)
}

func TestRehome_Names(
	t *testing.T,
) {
	tests := []struct {
		name string
		from domain.Namespace
		to   domain.Namespace
		want error
	}{
		{name: "the same row", from: stableRow, to: stableRow},
		{name: "an old name that is none", from: "nope", to: nightlyRow, want: ErrInvalidNamespace},
		{name: "a new name that is none", from: stableRow, to: "nope", want: ErrInvalidNamespace},
		{name: "an old name without a version", from: "github.com/u/r", to: nightlyRow, want: ErrInvalidNamespace},
		{name: "a new name without a version", from: stableRow, to: "github.com/u/r", want: ErrInvalidNamespace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()

			err := openVault(t, nsDir).Rehome(context.Background(), tt.from, tt.to, rowsOf())

			require.ErrorIs(t, err, tt.want)
			assert.Empty(t, recordedRows(t, nsDir))
		})
	}
}

func TestRehome_BothWaysAtOnce_LosesNoFiles(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	dir := workDirWithSave(t, v, stableRow)
	var both sync.WaitGroup
	both.Go(func() { _ = v.Rehome(ctx, stableRow, nightlyRow, rowsOf()) })
	both.Go(func() { _ = v.Rehome(ctx, nightlyRow, stableRow, rowsOf()) })

	both.Wait()

	requireSaveOf(t, dir, stableRow)
	assert.Contains(t, dirsOf(t, v, stableRow, nightlyRow), dir)
}

func linkFolder(
	t *testing.T,
	folder string,
	link string,
) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("this machine makes no links: %v", err)
	}
}

func TestRehome_NewNameWhoseRemovalFailed_IsFree(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	left := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	t.Cleanup(holdFile(t, left))
	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))
	dir := workDirWithSave(t, v, betaRow)

	require.NoError(t, v.Rehome(ctx, betaRow, nightlyRow, rowsOf()))

	assert.Equal(t, []string{dir}, dirsOf(t, v, nightlyRow))
	requireSaveOf(t, dir, betaRow)
}

func TestRehome_NewNameUsedAgainAfterAFailedRemoval_IsTaken(
	t *testing.T,
) {
	ctx := context.Background()
	v := openVault(t, t.TempDir())
	left := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	release := holdFile(t, left)
	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))
	release()
	require.Equal(t, []string{left}, dirsOf(t, v, nightlyRow))
	workDirWithSave(t, v, betaRow)

	err := v.Rehome(ctx, betaRow, nightlyRow, rowsOf())

	assert.ErrorIs(t, err, ErrWorkDirTaken)
}

func TestRehome_LinkUnderTheNewName_IsLeftAlone(
	t *testing.T,
) {
	nsDir := t.TempDir()
	drive := t.TempDir()
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	link := filepath.Join(nsDir, "github.com", "u", "r@nightly")
	linkFolder(t, drive, link)
	writeFile(t, filepath.Join(drive, ".DS_Store"), "")

	require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow, rowsOf()))

	assert.FileExists(t, filepath.Join(drive, ".DS_Store"))
	_, err := os.Lstat(link)
	assert.NoError(t, err)
}

func TestMovedFolders_WhoHasTheFolderOfWhom(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	workDirWithSave(t, v, games.WithRef("v1"))
	require.NoError(t, v.Rehome(ctx, stableRow, betaRow, rowsOf()))

	moved, err := v.MovedFolders()

	require.NoError(t, err)
	assert.Equal(t, map[domain.Namespace]domain.Namespace{betaRow: stableRow}, moved)
}
