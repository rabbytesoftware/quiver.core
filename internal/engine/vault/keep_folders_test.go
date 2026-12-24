package vault

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

const (
	outerRow   = domain.Namespace("github.com/u/r@release")
	innerRow   = domain.Namespace("github.com/u/r@release/1")
	nextRow    = domain.Namespace("github.com/u/r@release/2")
	innermost  = domain.Namespace("github.com/u/r@release/1/hotfix")
	loudOuter  = domain.Namespace("github.com/u/r@Release")
	loudInner  = domain.Namespace("github.com/u/r@Release/1")
	quietInner = domain.Namespace("github.com/u/r@feat/x")
	otherInner = domain.Namespace("github.com/u/r@feat/X")
)

func earlierFolder(
	t *testing.T,
	nsDir string,
	ns domain.Namespace,
) string {
	t.Helper()
	dir := filepath.Join(nsDir, filepath.FromSlash(ns.String()))
	require.NoError(t, os.MkdirAll(dir, 0o700))
	writeFile(t, filepath.Join(dir, saveFile), ns.String())
	return dir
}

func earlierFolders(
	t *testing.T,
	nsDir string,
	rows []domain.Namespace,
) {
	t.Helper()
	for _, ns := range rows {
		earlierFolder(t, nsDir, ns)
	}
}

func TestKeepFolders(
	t *testing.T,
) {
	tests := []struct {
		name   string
		onDisk []domain.Namespace
		rows   []domain.Namespace
		want   map[domain.Namespace]folderrecord.Entry
	}{
		{name: "nothing installed", want: map[domain.Namespace]folderrecord.Entry{}},
		{
			name:   "one row beside another needs no record",
			onDisk: []domain.Namespace{stableRow, nightlyRow},
			rows:   []domain.Namespace{stableRow, nightlyRow},
			want:   map[domain.Namespace]folderrecord.Entry{},
		},
		{
			name:   "one inside the other, whichever comes first",
			onDisk: []domain.Namespace{outerRow, innerRow, innermost},
			rows:   []domain.Namespace{outerRow, innermost, innerRow},
			want: map[domain.Namespace]folderrecord.Entry{
				outerRow:  {Folder: outerRow.String()},
				innerRow:  {Folder: innerRow.String()},
				innermost: {Folder: innermost.String()},
			},
		},
		{
			name:   "both under earlier names",
			onDisk: []domain.Namespace{loudOuter, loudInner},
			rows:   []domain.Namespace{loudOuter, loudInner},
			want: map[domain.Namespace]folderrecord.Entry{
				loudOuter: {Folder: loudOuter.String()},
				loudInner: {Folder: loudInner.String()},
			},
		},
		{
			name:   "a folder of the arrow itself, which no row had",
			onDisk: []domain.Namespace{outerRow, innerRow},
			rows:   []domain.Namespace{outerRow},
			want:   map[domain.Namespace]folderrecord.Entry{},
		},
		{
			name:   "names that are none",
			onDisk: []domain.Namespace{innerRow},
			rows:   []domain.Namespace{"github.com/u/..", innerRow},
			want:   map[domain.Namespace]folderrecord.Entry{innerRow: {Folder: innerRow.String()}},
		},
		{
			name:   "a row without a version, whose folder holds another's",
			onDisk: []domain.Namespace{"github.com/u/r", "github.com/u/r/tools@feat/x"},
			rows:   []domain.Namespace{"github.com/u/r", "github.com/u/r/tools@feat/x"},
			want: map[domain.Namespace]folderrecord.Entry{
				"github.com/u/r/tools@feat/x": {Folder: "github.com/u/r/tools@feat/x"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			earlierFolders(t, nsDir, tt.onDisk)

			openVault(t, nsDir, tt.rows...)
			openVault(t, nsDir, tt.rows...)

			assert.Equal(t, tt.want, recordedRows(t, nsDir))
		})
	}
}

func TestKeepFolders_NamesThatDifferOnlyInCase_AreNotRecordedTwice(
	t *testing.T,
) {
	nsDir := t.TempDir()
	if caseInsensitive(t, nsDir) {
		t.Skip("the filesystem holds only one of the two")
	}
	first := earlierFolder(t, nsDir, quietInner)
	second := earlierFolder(t, nsDir, otherInner)

	v := openVault(t, nsDir, quietInner, otherInner)

	assert.Equal(t, first, dirsOf(t, v, quietInner)[0])
	assert.NotContains(t, []string{first, second}, dirsOf(t, v, otherInner)[0])
	requireSaveOf(t, second, otherInner)
}

func TestKeepFolders_FolderThatCannotBeRead_HoldsNoOtherUp(
	t *testing.T,
) {
	if os.Geteuid() <= 0 {
		t.Skip("this user may read every folder")
	}
	ctx := context.Background()
	other := domain.Namespace("github.com/u/other@feat/x")
	nsDir := t.TempDir()
	inner := earlierFolder(t, nsDir, innerRow)
	readable := earlierFolder(t, nsDir, other)
	outer := filepath.Dir(inner)
	require.NoError(t, os.Chmod(outer, 0o300))
	t.Cleanup(func() { _ = os.Chmod(outer, 0o700) })

	v := openVault(t, nsDir, innerRow, other)
	assert.Equal(t, []string{readable}, dirsOf(t, v, other))
	_, err := v.WorkDir(ctx, innerRow)
	require.ErrorIs(t, err, ErrFoldersNotKept)
	require.NoError(t, os.Chmod(outer, 0o700))
	require.NoError(t, v.DeleteWorkDir(ctx, outerRow, rowsOf(innerRow)))
	requireSaveOf(t, inner, innerRow)

	assert.Equal(t, []string{inner}, dirsOf(t, openVault(t, nsDir, innerRow, other), innerRow))
}

func TestKeepFolders_RowNobodyKnowsAbout_WaitsForTheNextStart(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	outer := earlierFolder(t, nsDir, outerRow)
	inner := earlierFolder(t, nsDir, innerRow)
	v := openVaultBeforeStart(t, nsDir)
	require.NoError(t, v.KeepFolders(ctx, []domain.Namespace{outerRow}, []domain.Namespace{innerRow, stableRow}))

	_, err := v.WorkDir(ctx, innerRow)
	require.ErrorIs(t, err, ErrFoldersNotKept)
	assert.Equal(t, []string{outer, filepath.Join(nsDir, "github.com", "u", "r@stable")}, dirsOf(t, v, outerRow, stableRow))
	require.NoError(t, v.DeleteWorkDir(ctx, outerRow, rowsOf(innerRow)))
	requireSaveOf(t, inner, innerRow)

	assert.Equal(t, []string{inner}, dirsOf(t, openVault(t, nsDir, innerRow), innerRow))
}

func TestKeepFolders_FoldersOfAnEarlierBuildMadeAfterTheFirstStart_AreKept(
	t *testing.T,
) {
	nsDir := t.TempDir()
	openVault(t, nsDir)
	outer := earlierFolder(t, nsDir, outerRow)
	inner := earlierFolder(t, nsDir, innerRow)

	v := openVault(t, nsDir, outerRow, innerRow)
	require.Equal(t, []string{outer, inner}, dirsOf(t, v, outerRow, innerRow))
	require.NoError(t, v.DeleteWorkDir(context.Background(), outerRow, rowsOf()))

	requireSaveOf(t, inner, innerRow)
}

func TestKeepFolders_NothingNew_WritesNothing(
	t *testing.T,
) {
	nsDir := t.TempDir()
	earlierFolders(t, nsDir, []domain.Namespace{outerRow, innerRow})
	openVault(t, nsDir, outerRow, innerRow)
	before := readFolderRecord(t, nsDir)

	openVault(t, nsDir, outerRow, innerRow)

	assert.Equal(t, before, readFolderRecord(t, nsDir))
}

func TestKeepFolders_FolderRecordedForAnother_IsNotGivenTwice(
	t *testing.T,
) {
	nsDir := t.TempDir()
	inner := earlierFolder(t, nsDir, innerRow)
	writeFolderRecord(t, nsDir, `{"github.com/u/r@nightly": {"folder": "github.com/u/r@release/1"}}`)

	v := openVault(t, nsDir, innerRow)

	assert.Equal(t, []string{inner}, dirsOf(t, v, nightlyRow))
	assert.NotContains(t, dirsOf(t, v, innerRow), inner)
}

func TestKeepFolders_FolderThatHasToGo_IsNotGivenToItsRow(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	earlierFolders(t, nsDir, []domain.Namespace{outerRow, innerRow})
	v := openVault(t, nsDir, outerRow)
	require.NoError(t, v.DeleteWorkDir(ctx, outerRow, rowsOf(innerRow)))

	openVault(t, nsDir, outerRow)

	assert.Empty(t, recordedRows(t, nsDir))
	assert.Len(t, orderedRemovals(t, nsDir), 1)
}

func TestKeepFolders_BeforeItRan_NothingIsGuessedOrDeleted(
	t *testing.T,
) {
	tests := []struct {
		name    string
		removed domain.Namespace
		others  []domain.Namespace
		want    []domain.Namespace
		later   []domain.Namespace
	}{
		{
			name:    "the inner one may be a folder of the outer arrow",
			removed: innerRow,
			others:  []domain.Namespace{outerRow},
			want:    []domain.Namespace{outerRow, innerRow},
			later:   []domain.Namespace{outerRow},
		},
		{
			name:    "the outer one may hold the folder of the inner arrow",
			removed: outerRow,
			others:  []domain.Namespace{innerRow},
			want:    []domain.Namespace{innerRow},
			later:   []domain.Namespace{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			both := []domain.Namespace{outerRow, innerRow}
			nsDir := t.TempDir()
			earlierFolders(t, nsDir, both)
			v := openVaultBeforeStart(t, nsDir)
			_, err := v.WorkDir(ctx, innerRow)
			require.ErrorIs(t, err, ErrFoldersNotKept)

			require.NoError(t, v.DeleteWorkDir(ctx, tt.removed, rowsOf(tt.others...)))
			assert.Equal(t, tt.want, savesIn(t, nsDir, both))
			require.NoError(t, openVault(t, nsDir).FinishRemovals(ctx, nil))

			assert.Equal(t, tt.later, savesIn(t, nsDir, both))
		})
	}
}

func TestNestedFolders_InnerAddedLater_NeverTakesAFolderOfTheOuterArrow(
	t *testing.T,
) {
	nsDir := t.TempDir()
	earlierFolder(t, nsDir, outerRow)
	own := earlierFolder(t, nsDir, innerRow)
	v := openVault(t, nsDir, outerRow)

	added := workDirWithSave(t, v, innerRow)
	require.NoError(t, v.DeleteWorkDir(context.Background(), innerRow, rowsOf()))

	assert.Equal(t, filepath.Join(nsDir, "github.com", "u", "r@release%2F1"), added)
	requireSaveOf(t, own, innerRow)
}

func TestNestedFolders_OuterAddedLater_HasAFolderOfItsOwn(
	t *testing.T,
) {
	nsDir := t.TempDir()
	inner := earlierFolder(t, nsDir, innerRow)
	v := openVault(t, nsDir, innerRow)

	added := workDirWithSave(t, v, outerRow)
	require.NoError(t, v.DeleteWorkDir(context.Background(), outerRow, rowsOf()))

	assert.Equal(t, filepath.Join(nsDir, "github.com", "u", "r@release~2"), added)
	assert.NoDirExists(t, added)
	requireSaveOf(t, inner, innerRow)
}

func TestNestedFolders_InnerSwitched_KeepsItsFiles(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	earlierFolder(t, nsDir, outerRow)
	inner := earlierFolder(t, nsDir, innerRow)
	v := openVault(t, nsDir, outerRow, innerRow)

	require.NoError(t, v.Rehome(ctx, innerRow, nextRow, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(ctx, innerRow, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(ctx, outerRow, rowsOf()))

	assert.Equal(t, []string{inner}, dirsOf(t, v, nextRow))
	requireSaveOf(t, inner, innerRow)
}

func TestNestedFolders_OuterSwitched_KeepsBoth(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	outer := earlierFolder(t, nsDir, outerRow)
	inner := earlierFolder(t, nsDir, innerRow)
	v := openVault(t, nsDir, outerRow, innerRow)

	require.NoError(t, v.Rehome(ctx, outerRow, stableRow, rowsOf()))
	require.NoError(t, v.DeleteWorkDir(ctx, outerRow, rowsOf()))

	assert.Equal(t, []string{outer, inner}, dirsOf(t, v, stableRow, innerRow))
	requireSaveOf(t, outer, outerRow)
	require.NoError(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))
	requireSaveOf(t, inner, innerRow)
}

func TestRehome_NewNameWhoseFolderHoldsOnlyAnotherOne_IsFree(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	outer := earlierFolder(t, nsDir, outerRow)
	inner := earlierFolder(t, nsDir, innerRow)
	v := openVault(t, nsDir, outerRow, innerRow)
	require.NoError(t, os.Remove(filepath.Join(outer, saveFile)))
	dir := workDirWithSave(t, v, stableRow)

	require.NoError(t, v.Rehome(ctx, stableRow, outerRow, rowsOf()))

	assert.Equal(t, []string{dir, inner}, dirsOf(t, v, outerRow, innerRow))
	requireSaveOf(t, inner, innerRow)
}

func TestUsage_OfTheOuterArrow_LeavesTheInnerOneOut(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	earlierFolder(t, nsDir, outerRow)
	earlierFolder(t, nsDir, innerRow)
	earlierFolder(t, nsDir, innermost)
	v := openVault(t, nsDir, outerRow, innerRow, innermost)

	got, err := v.Usage(ctx, outerRow)

	require.NoError(t, err)
	want := diskusage.Usage{Bytes: int64(len(outerRow)), Files: 1, MeasuredAt: got.MeasuredAt}
	assert.Equal(t, want, got)
}
