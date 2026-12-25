package vault

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestOrderRemoval_CoreStopsBeforeTheReaction(
	t *testing.T,
) {
	entry := folderrecord.Entry{Folder: stableRow.String(), MovedFrom: stableRow}
	tests := []struct {
		name     string
		catalog  []domain.Namespace
		wantRows map[domain.Namespace]folderrecord.Entry
		isKept   bool
	}{
		{name: "the catalog forgot the row", wantRows: map[domain.Namespace]folderrecord.Entry{}},
		{
			name:     "the catalog still has the row",
			catalog:  []domain.Namespace{nightlyRow},
			wantRows: map[domain.Namespace]folderrecord.Entry{nightlyRow: entry},
			isKept:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			dir := workDirWithSave(t, v, stableRow)
			require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

			require.NoError(t, v.OrderRemoval(ctx, nightlyRow))
			requireSaveOf(t, dir, stableRow)
			require.Equal(t,
				[]folderrecord.Removal{{Folder: stableRow.String(), Row: nightlyRow, MovedFrom: stableRow}},
				orderedRemovals(t, nsDir),
			)
			require.NoError(t, openVault(t, nsDir).FinishRemovals(ctx, tt.catalog))

			assert.Equal(t, tt.wantRows, recordedRows(t, nsDir))
			assert.Empty(t, orderedRemovals(t, nsDir))
			assert.Equal(t, tt.isKept, exists(filepath.Join(dir, saveFile)))
		})
	}
}

func TestOrderRemoval_IsCarriedOutByTheRemoval(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)

	require.NoError(t, v.OrderRemoval(ctx, stableRow))
	require.NoError(t, v.OrderRemoval(ctx, stableRow))
	require.Len(t, orderedRemovals(t, nsDir), 1)
	require.NoError(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))

	assert.NoDirExists(t, dir)
	assert.Empty(t, orderedRemovals(t, nsDir))
}

func TestOrderRemoval_IsRefused(
	t *testing.T,
) {
	tests := []struct {
		name    string
		row     domain.Namespace
		arrange func(
			t *testing.T,
			nsDir string,
		)
		wantErr string
	}{
		{name: "a name that is none", row: "nope", arrange: func(*testing.T, string) {}, wantErr: ErrInvalidNamespace.Error()},
		{
			name:    "a list that can't be written",
			row:     stableRow,
			arrange: func(t *testing.T, nsDir string) { blockRecord(t, nsDir) },
			wantErr: "lock",
		},
		{
			name: "locks that can't be taken",
			row:  stableRow,
			arrange: func(t *testing.T, nsDir string) {
				require.NoError(t, os.RemoveAll(filepath.Join(nsDir, "folders.json.locks")))
				writeFile(t, filepath.Join(nsDir, "folders.json.locks"), "")
			},
			wantErr: "hold",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			dir := workDirWithSave(t, v, stableRow)
			tt.arrange(t, nsDir)

			err := v.OrderRemoval(context.Background(), tt.row)

			require.ErrorContains(t, err, tt.wantErr)
			requireSaveOf(t, dir, stableRow)
		})
	}
}

func TestDeleteWorkDir_RecordThatCannotBeReplaced_DeletesNothing(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))
	release := blockRecord(t, nsDir)

	require.Error(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))

	requireSaveOf(t, dir, stableRow)
	release()
	require.NoError(t, v.DeleteWorkDir(ctx, nightlyRow, rowsOf()))
	assert.Empty(t, recordedRows(t, nsDir))
}

func TestFinishRemovals_RowThatIsBack_HasItsFilesAgain(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	release := holdFile(t, dir)
	require.Error(t, v.DeleteWorkDir(ctx, stableRow, rowsOf()))
	release()
	writeFile(t, filepath.Join(dir, saveFile), stableRow.String())
	restarted := openVault(t, nsDir)

	require.NoError(t, restarted.FinishRemovals(ctx, []domain.Namespace{stableRow}))

	assert.Empty(t, orderedRemovals(t, nsDir))
	assert.Equal(t, map[domain.Namespace]folderrecord.Entry{stableRow: {Folder: stableRow.String()}}, recordedRows(t, nsDir))
	assert.Equal(t, []string{dir}, dirsOf(t, restarted, stableRow))
	requireSaveOf(t, dir, stableRow)
}
