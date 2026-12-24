package folderrecord_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

const (
	recordName = "folders.json"
	backupName = "folders.json.bak"
	rowA       = domain.Namespace("h/u/r@a")
	rowB       = domain.Namespace("h/u/r@b")
)

type entries = map[domain.Namespace]folderrecord.Entry

func movedRow() entries {
	return entries{rowB: {Folder: "h/u/r@a", MovedFrom: rowA}}
}

func writes(
	name string,
	content string,
) func(t *testing.T, dir string) {
	return func(t *testing.T, dir string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
}

func records(
	content string,
) func(t *testing.T, dir string) {
	return writes(recordName, content)
}

func makes(
	folder ...string,
) func(t *testing.T, dir string) {
	return func(t *testing.T, dir string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Join(append([]string{dir}, folder...)...), 0o700))
	}
}

func replaceWith(
	record folderrecord.FolderRecord,
	wanted entries,
) error {
	return record.Change(func(current entries) (bool, error) {
		clear(current)
		maps.Copy(current, wanted)
		return true, nil
	})
}

func TestFolderRecord_Read(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, dir string)
		want    entries
		wantErr string
	}{
		{name: "nothing recorded yet", arrange: func(*testing.T, string) {}, want: entries{}},
		{
			name: "a row in the folder of another, and one being removed",
			arrange: records(`{"version": 1, "folders": {
				"h/u/r@b": {"folder": "h/u/r@a", "moved_from": "h/u/r@a"},
				"h/u/r@c": {"folder": "h/u/r@c", "removing": true}}}`),
			want: entries{
				rowB:      {Folder: "h/u/r@a", MovedFrom: rowA},
				"h/u/r@c": {Folder: "h/u/r@c", Removing: true},
			},
		},
		{name: "cut short", arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"fol`), wantErr: "unexpected end"},
		{name: "no list of folders", arrange: records(`{"version": 1}`), wantErr: "no list of folders"},
		{name: "a newer format", arrange: records(`{"version": 2, "folders": {}}`), wantErr: "its format is 2"},
		{name: "no format", arrange: records(`{"h/u/r@b": {"folder": "h/u/r@a"}}`), wantErr: "its format is 0"},
		{name: "a folder in its place", arrange: makes(recordName), wantErr: "folders.json"},
		{name: "gone, and only the copy is left", arrange: writes(backupName, `{}`), wantErr: "folders.json.bak"},
		{
			name:    "the folder of a whole user",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "h/u"}}}`),
			wantErr: "is not the folder of one arrow",
		},
		{
			name:    "a folder that climbs up to a whole user",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "h/u/r/.."}}}`),
			wantErr: "is not the folder of one arrow",
		},
		{
			name:    "a folder outside",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "../../../elsewhere"}}}`),
			wantErr: "is not the folder of one arrow",
		},
		{
			name:    "a folder from the root of the disk",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "/h/u/r"}}}`),
			wantErr: "is not the folder of one arrow",
		},
		{
			name:    "the record as a folder",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "Folders.json/u/r"}}}`),
			wantErr: "is not the folder of one arrow",
		},
		{
			name: "one folder for two rows",
			arrange: records(`{"version": 1, "folders": {
				"h/u/r@b": {"folder": "h/u/r@a"}, "h/u/r@c": {"folder": "h/U/R@a"}}}`),
			wantErr: "name the same folder",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.arrange(t, dir)

			got, err := folderrecord.New(dir).Read()

			assert.Equal(t, tt.want, got)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, folderrecord.ErrUnreadable)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestFolderRecord_Change_LostRecordIsGotBackFromTheCopy(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "not", "made", "yet")
	record := folderrecord.New(dir)
	require.NoError(t, replaceWith(record, entries{rowA: {Folder: "h/u/r@a~2"}}))
	require.NoError(t, replaceWith(record, movedRow()))
	got, err := folderrecord.New(dir).Read()
	require.NoError(t, err)
	require.Equal(t, movedRow(), got)
	require.NoError(t, os.Remove(filepath.Join(dir, recordName)))

	_, err = record.Read()
	require.ErrorIs(t, err, folderrecord.ErrUnreadable)
	require.ErrorIs(t, replaceWith(record, entries{}), folderrecord.ErrUnreadable)
	require.NoError(t, os.Rename(filepath.Join(dir, backupName), filepath.Join(dir, recordName)))

	got, err = record.Read()
	require.NoError(t, err)
	assert.Equal(t, movedRow(), got)
}

func TestFolderRecord_Change_BringsAnOldCopyUpToDate(
	t *testing.T,
) {
	dir := t.TempDir()
	current := `{"version": 1, "folders": {"h/u/r@b": {"folder": "h/u/r@a"}}}`
	records(current)(t, dir)
	writes(backupName, `{"version": 1, "folders": {}}`)(t, dir)

	err := folderrecord.New(dir).Change(func(entries) (bool, error) { return false, nil })

	require.NoError(t, err)
	got, err := os.ReadFile(filepath.Join(dir, backupName))
	require.NoError(t, err)
	assert.JSONEq(t, current, string(got))
}

func TestFolderRecord_Change_AfterAWriteThatNeverFinished(
	t *testing.T,
) {
	dir := t.TempDir()
	record := folderrecord.New(dir)
	require.NoError(t, replaceWith(record, movedRow()))
	writes("folders.json.123.tmp", `{"version": 1, "fol`)(t, dir)

	got, err := record.Read()
	require.NoError(t, err)
	require.Equal(t, movedRow(), got)
	require.NoError(t, replaceWith(record, movedRow()))

	left, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestFolderRecord_Change_ReplacesAReadOnlyRecord(
	t *testing.T,
) {
	dir := t.TempDir()
	record := folderrecord.New(dir)
	require.NoError(t, replaceWith(record, entries{}))
	require.NoError(t, os.Chmod(filepath.Join(dir, recordName), 0o400))

	require.NoError(t, replaceWith(record, movedRow()))

	got, err := record.Read()
	require.NoError(t, err)
	assert.Equal(t, movedRow(), got)
}

func TestFolderRecord_Change_WritesOnlyWhatChanged(
	t *testing.T,
) {
	refused := errors.New("refused")
	tests := []struct {
		name    string
		changed bool
		err     error
	}{
		{name: "nothing changed"},
		{name: "refused", changed: true, err: refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			err := folderrecord.New(dir).Change(func(entries) (bool, error) { return tt.changed, tt.err })

			require.ErrorIs(t, err, tt.err)
			assert.NoFileExists(t, filepath.Join(dir, recordName))
		})
	}
}

func TestFolderRecord_Change_Failure(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, dir string)
		wanted  entries
		wantErr string
	}{
		{name: "the lock can't be made", arrange: makes("folders.json.lock"), wantErr: "lock"},
		{
			name:    "a list that could not be read back",
			arrange: func(*testing.T, string) {},
			wanted:  entries{rowB: {Folder: "h/u"}},
			wantErr: "encode",
		},
		{
			name: "the copy can't be written",
			arrange: func(t *testing.T, dir string) {
				records(`{"version": 1, "folders": {}}`)(t, dir)
				makes(backupName, "held")(t, dir)
			},
			wanted:  movedRow(),
			wantErr: "write the copy",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.arrange(t, dir)
			record := folderrecord.New(dir)

			err := replaceWith(record, tt.wanted)

			require.ErrorContains(t, err, tt.wantErr)
			got, err := record.Read()
			require.NoError(t, err)
			assert.Equal(t, entries{}, got)
		})
	}
}

func TestFolderRecord_Change_FolderThatCannotBeMade(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "namespaces")
	require.NoError(t, os.WriteFile(dir, nil, 0o600))

	assert.Error(t, replaceWith(folderrecord.New(dir), entries{}))
}

func TestFolderRecord_Change_SeveralOwnersAtOnce_LoseNothing(
	t *testing.T,
) {
	dir := t.TempDir()
	rows := []domain.Namespace{"h/u/r@1", "h/u/r@2", "h/u/r@3", "h/u/r@4", "h/u/r@5", "h/u/r@6"}
	want := entries{}
	owners := sync.WaitGroup{}
	for _, ns := range rows {
		want[ns] = folderrecord.Entry{Folder: ns.String()}
		owners.Go(func() {
			assert.NoError(t, folderrecord.New(dir).Change(func(current entries) (bool, error) {
				current[ns] = folderrecord.Entry{Folder: ns.String()}
				return true, nil
			}))
		})
	}

	owners.Wait()

	got, err := folderrecord.New(dir).Read()
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
