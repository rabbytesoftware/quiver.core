package vault

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/mocks"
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

func TestDeleteWorkDir_FilesThatCannotBeDeleted_StayOrdered(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	release := holdFile(t, dir)

	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))

	assert.Empty(t, recordedRows(t, nsDir))
	assert.Equal(t,
		[]folderrecord.Removal{{Folder: stableRow.String(), Row: nightlyRow, MovedFrom: stableRow}},
		orderedRemovals(t, nsDir),
	)
	release()
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))
	assert.NoDirExists(t, dir)
	assert.Empty(t, orderedRemovals(t, nsDir))
}

func TestDeleteWorkDir_RecordLostAfterASwitch_KeepsTheFilesOfTheOther(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	record := filepath.Join(nsDir, "folders.json")
	require.NoError(t, os.Remove(record))
	restarted := openVaultBeforeStart(t, nsDir)

	_, err := restarted.WorkDir(ctx, stableRow)
	require.ErrorIs(t, err, ErrFoldersUnreadable)
	require.ErrorIs(t, restarted.DeleteWorkDir(ctx, stableRow, rowsOf()), ErrFoldersUnreadable)
	require.NoError(t, os.Rename(record+".bak", record))

	assert.Equal(t, []string{dir, dir + "~2"}, dirsOf(t, restarted, nightlyRow, stableRow))
	requireSaveOf(t, dir, stableRow)
}

func TestDeleteWorkDir_NameThatIsNoFolderOfOneArrow_DeletesNothing(
	t *testing.T,
) {
	for _, ns := range []domain.Namespace{"github.com/u/..", "folders.json/u/r@stable"} {
		t.Run(ns.String(), func(t *testing.T) {
			v := openVault(t, t.TempDir())
			dir := workDirWithSave(t, v, stableRow)

			require.ErrorIs(t, v.DeleteWorkDir(context.Background(), ns, rowsOf()), ErrInvalidNamespace)
			_, err := v.WorkDir(context.Background(), ns)
			require.ErrorIs(t, err, ErrInvalidNamespace)

			requireSaveOf(t, dir, stableRow)
		})
	}
}

func TestDeleteWorkDir_FolderGivenAwayInBetween_IsKept(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	v.(*store).folders = &racedRecord{
		FolderRecord: folderrecord.New(nsDir),
		before: func() {
			writeFile(t, filepath.Join(nsDir, "folders.json"),
				`{"version": 1, "revision": 9, "folders":
					{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}}`)
		},
	}

	require.NoError(t, v.DeleteWorkDir(context.Background(), stableRow, rowsOf()))

	requireSaveOf(t, dir, stableRow)
}

func TestDeleteWorkDir_RemovesDirectoryAndEmptyParents(
	t *testing.T,
) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	dir, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	require.DirExists(t, dir)

	require.NoError(t, v.DeleteWorkDir(context.Background(), ns, rowsOf()))

	assert.NoDirExists(t, dir)
	assert.NoDirExists(t, filepath.Dir(dir))
	assert.NoDirExists(t, filepath.Dir(filepath.Dir(dir)))
}

func TestDeleteWorkDir_KeepsNonEmptyParents(
	t *testing.T,
) {
	v := newTestVault(t)
	ns1 := domain.Namespace("example.com/user/repo-a")
	ns2 := domain.Namespace("example.com/user/repo-b")

	dir1, err := v.WorkDir(context.Background(), ns1)
	require.NoError(t, err)
	_, err = v.WorkDir(context.Background(), ns2)
	require.NoError(t, err)

	require.NoError(t, v.DeleteWorkDir(context.Background(), ns1, rowsOf()))

	assert.NoDirExists(t, dir1)
	assert.DirExists(t, filepath.Dir(dir1))
}

func TestDeleteWorkDir_Idempotent(
	t *testing.T,
) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.DeleteWorkDir(context.Background(), ns, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(context.Background(), ns, rowsOf()))
}

func TestDeleteWorkDir_InvalidNamespace_ReturnsError(
	t *testing.T,
) {
	v := newTestVault(t)

	err := v.DeleteWorkDir(context.Background(), domain.Namespace("../../../etc/passwd"), rowsOf())

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

func TestDeleteWorkDir_BothOfTheEarlierLayoutInstalled(
	t *testing.T,
) {
	tests := []struct {
		name    string
		removed domain.Namespace
		kept    domain.Namespace
	}{
		{name: "the outer one goes", removed: outerRow, kept: innerRow},
		{name: "the inner one goes", removed: innerRow, kept: outerRow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			dirs := map[domain.Namespace]string{
				outerRow: earlierFolder(t, nsDir, outerRow),
				innerRow: earlierFolder(t, nsDir, innerRow),
			}
			v := openVault(t, nsDir, outerRow, innerRow)
			require.Equal(t, []string{dirs[outerRow], dirs[innerRow]}, dirsOf(t, v, outerRow, innerRow))

			require.NoError(t, v.DeleteWorkDir(context.Background(), tt.removed, rowsOf(tt.kept)))

			requireSaveOf(t, dirs[tt.kept], tt.kept)
			assert.NoFileExists(t, filepath.Join(dirs[tt.removed], saveFile))
			assert.Empty(t, orderedRemovals(t, nsDir))
			assert.Equal(t, []string{dirs[tt.kept]}, dirsOf(t, v, tt.kept))
			require.NoError(t, v.DeleteWorkDir(context.Background(), tt.kept, rowsOf()))
			assert.NoDirExists(t, dirs[outerRow])
		})
	}
}

func TestDeleteWorkDir_FolderAnotherRowCouldOwn_Stays(
	t *testing.T,
) {
	tools := domain.Namespace("github.com/u/r/tools@v1")
	tests := []struct {
		name    string
		onDisk  []domain.Namespace
		used    []domain.Namespace
		removed domain.Namespace
		catalog []domain.Namespace
		want    []domain.Namespace
		ordered []folderrecord.Removal
	}{
		{
			name:    "a child without a runtime",
			onDisk:  []domain.Namespace{outerRow, innerRow},
			used:    []domain.Namespace{outerRow},
			removed: outerRow,
			catalog: []domain.Namespace{innerRow},
			want:    []domain.Namespace{innerRow},
			ordered: []folderrecord.Removal{{Folder: outerRow.String(), Row: outerRow}},
		},
		{
			name:    "a child of a child",
			onDisk:  []domain.Namespace{outerRow, innerRow, innermost},
			used:    []domain.Namespace{outerRow},
			removed: outerRow,
			catalog: []domain.Namespace{innermost},
			want:    []domain.Namespace{innermost},
			ordered: []folderrecord.Removal{{Folder: outerRow.String(), Row: outerRow}},
		},
		{
			name:    "the arrows below a name without a version",
			onDisk:  []domain.Namespace{"github.com/u/r", tools},
			removed: "github.com/u/r",
			catalog: []domain.Namespace{tools},
			want:    []domain.Namespace{tools},
			ordered: []folderrecord.Removal{{Folder: "github.com/u/r", Row: "github.com/u/r"}},
		},
		{
			name:    "a child that isn't in the catalog",
			onDisk:  []domain.Namespace{outerRow, innerRow},
			used:    []domain.Namespace{outerRow},
			removed: outerRow,
			catalog: []domain.Namespace{stableRow},
			want:    []domain.Namespace{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			earlierFolders(t, nsDir, tt.onDisk)
			v := openVault(t, nsDir, tt.used...)

			require.NoError(t, v.DeleteWorkDir(context.Background(), tt.removed, rowsOf(tt.catalog...)))

			assert.Equal(t, tt.want, savesIn(t, nsDir, tt.onDisk))
			assert.Equal(t, tt.ordered, orderedRemovals(t, nsDir))
		})
	}
}

func savesIn(
	t *testing.T,
	nsDir string,
	rows []domain.Namespace,
) []domain.Namespace {
	t.Helper()
	found := []domain.Namespace{}
	for _, ns := range rows {
		if exists(filepath.Join(nsDir, filepath.FromSlash(ns.String()), saveFile)) {
			found = append(found, ns)
		}
	}
	return found
}

func TestDeleteWorkDir_NamesThatDifferOnlyInCase(
	t *testing.T,
) {
	nsDir := t.TempDir()
	if !caseInsensitive(t, nsDir) {
		t.Skip("the filesystem tells the two spellings apart")
	}
	loud, quiet := domain.Namespace("github.com/u/r@V1"), domain.Namespace("github.com/u/r@v1")
	dir := earlierFolder(t, nsDir, loud)
	v := openVault(t, nsDir, loud)

	require.NoError(t, v.DeleteWorkDir(context.Background(), loud, rowsOf(quiet)))
	requireSaveOf(t, dir, loud)
	require.NoError(t, openVault(t, nsDir).FinishRemovals(context.Background(), []domain.Namespace{quiet}))
	requireSaveOf(t, dir, loud)
	require.NoError(t, openVault(t, nsDir).FinishRemovals(context.Background(), nil))

	assert.NoDirExists(t, dir)
}

func TestDeleteWorkDir_AfterASwitch_TheRowItCameFromDoesNotCount(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf(stableRow)))

	assert.NoDirExists(t, dir)
	assert.Empty(t, orderedRemovals(t, nsDir))
}

func TestDeleteWorkDir_FolderLeftUnderItsOwnName_GoesToo(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	left := workDirWithSave(t, v, nightlyRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	requireSaveOf(t, left, nightlyRow)

	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))

	assert.NoDirExists(t, dir)
	assert.NoDirExists(t, left)
	assert.Empty(t, orderedRemovals(t, nsDir))
}

func TestDeleteWorkDir_CatalogThatCannotBeRead_DeletesLater(
	t *testing.T,
) {
	ctx := context.Background()
	broken := errors.New("disk full")
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)

	err := v.DeleteWorkDir(ctx, stableRow, func(context.Context) ([]domain.Namespace, error) { return nil, broken })

	require.ErrorIs(t, err, broken)
	requireSaveOf(t, dir, stableRow)
	require.NoError(t, openVault(t, nsDir).FinishRemovals(ctx, nil))
	assert.NoDirExists(t, dir)
	assert.Empty(t, orderedRemovals(t, nsDir))
}

func TestFinishRemovals_OneThatFails_HoldsNoOtherUp(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	stays, goes := workDirWithSave(t, v, betaRow), workDirWithSave(t, v, stableRow)
	release := holdFile(t, stays)
	defer release()
	releaseOther := holdFile(t, goes)
	require.Error(t, v.DeleteWorkDir(ctx, betaRow, rowsOf()))
	require.Error(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))
	releaseOther()

	require.Error(t, openVault(t, nsDir).FinishRemovals(ctx, nil))

	assert.NoDirExists(t, goes)
	assert.Equal(t, []folderrecord.Removal{{Folder: betaRow.String(), Row: betaRow}}, orderedRemovals(t, nsDir))
}

func TestFinishRemovals_ListOrLocksThatCannotBeUsed_DeleteNothing(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(
			t *testing.T,
			nsDir string,
		)
		wantErr string
	}{
		{
			name: "a list that can't be read",
			arrange: func(t *testing.T, nsDir string) {
				writeFile(t, filepath.Join(nsDir, "folders.json"), "")
			},
			wantErr: "folders.json",
		},
		{
			name: "locks that can't be taken",
			arrange: func(t *testing.T, nsDir string) {
				require.NoError(t, os.RemoveAll(filepath.Join(nsDir, "folders.json.locks")))
				writeFile(t, filepath.Join(nsDir, "folders.json.locks"), "")
			},
			wantErr: "hold",
		},
		{
			name:    "a list that can't be written",
			arrange: func(t *testing.T, nsDir string) { blockRecord(t, nsDir) },
			wantErr: "lock",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			kept := workDirWithSave(t, v, betaRow)
			dir := workDirWithSave(t, v, stableRow)
			release := holdFile(t, dir)
			require.Error(t, v.DeleteWorkDir(context.Background(), stableRow, rowsOf(betaRow)))
			release()
			tt.arrange(t, nsDir)

			err := v.FinishRemovals(context.Background(), []domain.Namespace{betaRow})

			require.ErrorContains(t, err, tt.wantErr)
			requireSaveOf(t, kept, betaRow)
		})
	}
}

func TestRemoveIfEmpty(
	t *testing.T,
) {
	tests := []struct {
		name  string
		files []string
		want  bool
	}{
		{name: "nothing in it", want: true},
		{name: "only what the Finder left", files: []string{".DS_Store", "._save"}, want: true},
		{name: "a file", files: []string{".DS_Store", "save"}},
		{name: "a name too short to be the Finder's", files: []string{"._"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeEmptyFiles(t, dir, tt.files)

			assert.Equal(t, tt.want, removeIfEmpty(dir))

			left, _ := os.ReadDir(dir)
			assert.Equal(t, tt.want, len(left) == 0)
			assert.Equal(t, !tt.want, exists(dir))
		})
	}
}

func TestRemoveIfEmpty_WhatIsNoFolder_Stays(
	t *testing.T,
) {
	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, file, "")

	assert.False(t, removeIfEmpty(file))
	assert.False(t, removeIfEmpty(filepath.Join(filepath.Dir(file), "none")))
	assert.FileExists(t, file)
}

func TestRehome_EmptyFolderAnotherRowCouldOwn_Stays(
	t *testing.T,
) {
	loud, sameFolder := domain.Namespace("github.com/u/r@Nightly"), domain.Namespace("github.com/u/r@%4Eightly")
	tests := []struct {
		name    string
		catalog func(ctx context.Context) ([]domain.Namespace, error)
		isKept  bool
	}{
		{name: "nobody", catalog: rowsOf(stableRow, loud, betaRow)},
		{name: "a row whose earlier folder has that name", catalog: rowsOf(sameFolder), isKept: true},
		{
			name:    "a catalog that can't be read",
			catalog: func(context.Context) ([]domain.Namespace, error) { return nil, errors.New("disk full") },
			isKept:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			v := openVault(t, t.TempDir())
			dir := workDirWithSave(t, v, stableRow)
			empty := dirsOf(t, v, loud)[0]

			require.NoError(t, v.Rehome(ctx, stableRow, loud, tt.catalog))

			assert.Equal(t, []string{dir}, dirsOf(t, v, loud))
			assert.Equal(t, tt.isKept, exists(empty))
		})
	}
}
