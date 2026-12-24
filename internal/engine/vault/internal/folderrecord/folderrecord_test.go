package folderrecord_test

import (
	"bytes"
	"errors"
	"log/slog"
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
	return record.Change(func(current *folderrecord.Folders) (bool, error) {
		current.Rows = wanted
		return true, nil
	})
}

func readBack(
	t *testing.T,
	dir string,
	file string,
) string {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, file))
	require.NoError(t, err)
	return string(got)
}

func TestFolderRecord_Read(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, dir string)
		want    folderrecord.Folders
	}{
		{
			name:    "nothing recorded yet",
			arrange: func(*testing.T, string) {},
			want:    folderrecord.Folders{Rows: entries{}, IsNew: true},
		},
		{
			name:    "an empty list",
			arrange: records(`{"version": 1, "revision": 3, "folders": {}}`),
			want:    folderrecord.Folders{Rows: entries{}},
		},
		{
			name: "a row in the folder of another, and folders that have to go",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "h/u/r@a", "moved_from": "h/u/r@a"}},
				"removals": [{"folder": "h/u/r@c", "row": "h/u/r@d", "moved_from": "h/u/r@c"},
					{"folder": "h/u/r", "row": "h/u/r", "unproven": true}]}`),
			want: folderrecord.Folders{
				Rows: movedRow(),
				Removals: []folderrecord.Removal{
					{Folder: "h/u/r@c", Row: "h/u/r@d", MovedFrom: "h/u/r@c"},
					{Folder: "h/u/r", Row: "h/u/r", Unproven: true},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.arrange(t, dir)

			got, err := folderrecord.New(dir).Read()

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFolderRecord_Read_ListThatCannotBeTrusted(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, dir string)
		wantErr string
	}{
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
		{
			name: "one folder for a row and a removal",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "h/u/r@a"}},
				"removals": [{"folder": "h/u/R@a", "row": "h/u/r@a"}]}`),
			wantErr: "name the same folder",
		},
		{
			name:    "a removal of a whole user",
			arrange: records(`{"version": 1, "folders": {}, "removals": [{"folder": "h/u", "row": "h/u/r@a"}]}`),
			wantErr: "is not the folder of one arrow",
		},
		{
			name:    "the folder of a repository, which holds the ones of others",
			arrange: records(`{"version": 1, "folders": {"h/u/r@b": {"folder": "h/u/r"}}}`),
			wantErr: "is not the folder of one arrow",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.arrange(t, dir)

			got, err := folderrecord.New(dir).Read()

			require.ErrorIs(t, err, folderrecord.ErrUnreadable)
			require.ErrorContains(t, err, tt.wantErr)
			assert.Equal(t, folderrecord.Folders{}, got)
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
	require.Equal(t, movedRow(), got.Rows)
	require.NoError(t, os.Remove(filepath.Join(dir, recordName)))

	_, err = record.Read()
	require.ErrorIs(t, err, folderrecord.ErrUnreadable)
	require.ErrorIs(t, replaceWith(record, entries{}), folderrecord.ErrUnreadable)
	require.NoError(t, os.Rename(filepath.Join(dir, backupName), filepath.Join(dir, recordName)))

	got, err = record.Read()
	require.NoError(t, err)
	assert.Equal(t, movedRow(), got.Rows)
}

func TestFolderRecord_Change_BringsAnOldCopyUpToDate(
	t *testing.T,
) {
	dir := t.TempDir()
	current := `{"version": 1, "revision": 2, "folders": {"h/u/r@b": {"folder": "h/u/r@a"}}}`
	records(current)(t, dir)
	writes(backupName, `{"version": 1, "revision": 1, "folders": {}}`)(t, dir)

	require.NoError(t, folderrecord.New(dir).Change(changesNothing))

	assert.Equal(t, current, readBack(t, dir, backupName))
	assert.Empty(t, asideIn(t, dir))
}

func changesNothing(
	*folderrecord.Folders,
) (bool, error) {
	return false, nil
}

func asideIn(
	t *testing.T,
	dir string,
) []string {
	t.Helper()
	found, err := os.ReadDir(dir)
	require.NoError(t, err)
	aside := []string{}
	for _, file := range found {
		if strings.HasPrefix(file.Name(), backupName+".") {
			aside = append(aside, file.Name())
		}
	}
	return aside
}

func TestFolderRecord_Change_OlderListPutBack_KeepsTheNewerOneAside(
	t *testing.T,
) {
	older := `{"version": 1, "revision": 1, "folders": {}}`
	tests := []struct {
		name         string
		newer        string
		wantRevision string
	}{
		{
			name:         "a newer copy",
			newer:        `{"version": 1, "revision": 7, "folders": {"h/u/r@b": {"folder": "h/u/r@a"}}}`,
			wantRevision: `"revision": 8`,
		},
		{
			name:         "a copy of the same age that says something else",
			newer:        `{"version": 1, "revision": 1, "folders": {"h/u/r@b": {"folder": "h/u/r@a"}}}`,
			wantRevision: `"revision": 2`,
		},
		{
			name:         "a copy that only a newer build can read",
			newer:        `{"version": 2, "revision": 9}`,
			wantRevision: `"revision": 2`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			records(older)(t, dir)
			writes(backupName, tt.newer)(t, dir)

			require.NoError(t, replaceWith(folderrecord.New(dir), movedRow()))

			aside := asideIn(t, dir)
			require.Len(t, aside, 1)
			assert.Equal(t, tt.newer, readBack(t, dir, aside[0]))
			assert.Contains(t, readBack(t, dir, recordName), tt.wantRevision)
			assert.Equal(t, readBack(t, dir, recordName), readBack(t, dir, backupName))
		})
	}
}

func TestFolderRecord_Change_AfterAWriteThatNeverFinished(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "home [of] a person")
	record := folderrecord.New(dir)
	require.NoError(t, replaceWith(record, movedRow()))
	writes("folders.json.123.tmp", `{"version": 1, "fol`)(t, dir)
	makes("folders.json.held.tmp", "by", "somebody")(t, dir)

	got, err := record.Read()
	require.NoError(t, err)
	require.Equal(t, movedRow(), got.Rows)
	require.NoError(t, replaceWith(record, movedRow()))

	assert.NoFileExists(t, filepath.Join(dir, "folders.json.123.tmp"))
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
	assert.Equal(t, movedRow(), got.Rows)
}

func answers(
	changed bool,
	err error,
) func(*folderrecord.Folders) (bool, error) {
	return func(*folderrecord.Folders) (bool, error) { return changed, err }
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

			err := folderrecord.New(dir).Change(answers(tt.changed, tt.err))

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
			assert.Equal(t, entries{}, got.Rows)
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

func adds(
	ns domain.Namespace,
) func(*folderrecord.Folders) (bool, error) {
	return func(current *folderrecord.Folders) (bool, error) {
		current.Rows[ns] = folderrecord.Entry{Folder: ns.String()}
		return true, nil
	}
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
		owners.Go(func() { assert.NoError(t, folderrecord.New(dir).Change(adds(ns))) })
	}

	owners.Wait()

	got, err := folderrecord.New(dir).Read()
	require.NoError(t, err)
	assert.Equal(t, want, got.Rows)
}

func changeLogged(
	t *testing.T,
	record folderrecord.FolderRecord,
) (logged string, err error) {
	t.Helper()
	written := &bytes.Buffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(written, nil)))
	defer slog.SetDefault(before)
	err = record.Change(changesNothing)
	return written.String(), err
}

func removeEach(
	t *testing.T,
	dir string,
	names []string,
) {
	t.Helper()
	for _, name := range names {
		require.NoError(t, os.Remove(filepath.Join(dir, name)))
	}
}

func TestFolderRecord_Change_ListAndCopyGone(
	t *testing.T,
) {
	const lost = "the list of arrow folders and its copy are gone"
	tests := []struct {
		name string
		gone []string
		want bool
	}{
		{name: "a home that never had them", gone: []string{recordName, backupName, "folders.json.lock"}},
		{name: "both lost", gone: []string{recordName, backupName}, want: true},
		{name: "nothing lost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			record := folderrecord.New(dir)
			require.NoError(t, replaceWith(record, movedRow()))
			removeEach(t, dir, tt.gone)

			logged, err := changeLogged(t, record)

			require.NoError(t, err)
			assert.Equal(t, tt.want, strings.Contains(logged, lost))
		})
	}
}
