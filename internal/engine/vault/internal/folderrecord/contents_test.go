package folderrecord_test

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestIsArrowFolder(
	t *testing.T,
) {
	tests := []struct {
		folder string
		want   bool
	}{
		{folder: "h/u/r", want: true},
		{folder: "h/u/r@stable", want: true},
		{folder: "h/u/r@release/1.0", want: true},
		{folder: "h/u/r/shop@stable", want: true},
		{folder: "h/folders.json/r@stable", want: true},
		{folder: `h/u/r\..\..`, want: runtime.GOOS != "windows"},
		{folder: ""},
		{folder: "h/u"},
		{folder: "h/u/"},
		{folder: "h/u/r/"},
		{folder: "h/u/.."},
		{folder: "h/u/r/.."},
		{folder: "../u/r"},
		{folder: "/h/u/r"},
		{folder: "folders.json/u/r"},
		{folder: "FOLDERS.json.bak/u/r"},
	}
	for _, tt := range tests {
		t.Run(tt.folder, func(t *testing.T) {
			assert.Equal(t, tt.want, folderrecord.IsArrowFolder(tt.folder))
		})
	}
}

func TestFolderRecord_Read_ListThatCannotBeTrusted(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(
			t *testing.T,
			dir string,
		)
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
