package folderrecord_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestFolderRecord_Read(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, path string)
		want    map[domain.Namespace]folderrecord.Entry
		wantErr bool
	}{
		{
			name:    "nothing recorded yet",
			arrange: func(*testing.T, string) {},
			want:    map[domain.Namespace]folderrecord.Entry{},
		},
		{
			name:    "a row in the folder of another",
			arrange: writes(`{"h/u/r@b": {"folder": "h/u/r@a", "moved_from": "h/u/r@a"}}`),
			want: map[domain.Namespace]folderrecord.Entry{
				"h/u/r@b": {Folder: "h/u/r@a", MovedFrom: "h/u/r@a"},
			},
		},
		{
			name:    "cut short",
			arrange: writes(`{"h/u/r@b": {"fol`),
			wantErr: true,
		},
		{
			name:    "no list of folders",
			arrange: writes(`null`),
			wantErr: true,
		},
		{
			name: "a folder in its place",
			arrange: func(t *testing.T, path string) {
				require.NoError(t, os.Mkdir(path, 0o700))
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.arrange(t, filepath.Join(dir, "folders.json"))

			got, err := folderrecord.New(dir).Read()

			assert.Equal(t, tt.wantErr, err != nil, "error: %v", err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFolderRecord_Replace_IsReadBackByAnother(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "not", "made", "yet")
	first := map[domain.Namespace]folderrecord.Entry{"h/u/r@b": {Folder: "h/u/r@a", MovedFrom: "h/u/r@a"}}
	second := map[domain.Namespace]folderrecord.Entry{"h/u/r@a": {Folder: "h/u/r@a~2"}}
	record := folderrecord.New(dir)
	require.NoError(t, record.Replace(first))

	require.NoError(t, record.Replace(second))

	got, err := folderrecord.New(dir).Read()
	require.NoError(t, err)
	assert.Equal(t, second, got)
	assert.NoFileExists(t, filepath.Join(dir, "folders.json.tmp"))
}

func TestFolderRecord_Replace_AfterAWriteThatNeverFinished(
	t *testing.T,
) {
	dir := t.TempDir()
	kept := map[domain.Namespace]folderrecord.Entry{"h/u/r@b": {Folder: "h/u/r@a"}}
	record := folderrecord.New(dir)
	require.NoError(t, record.Replace(kept))
	writes(`{"h/u/r@b": {"folder": "somewhere else, and much longer than what is written next`)(
		t,
		filepath.Join(dir, "folders.json.tmp"),
	)

	got, err := record.Read()
	require.NoError(t, err)
	assert.Equal(t, kept, got)

	require.NoError(t, record.Replace(kept))
	got, err = record.Read()
	require.NoError(t, err)
	assert.Equal(t, kept, got)
}

func TestFolderRecord_Replace_Failure(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, dir string)
	}{
		{
			name: "the folder can't be made",
			arrange: func(t *testing.T, dir string) {
				writes("a file")(t, dir)
			},
		},
		{
			name: "the new list can't be written",
			arrange: func(t *testing.T, dir string) {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "folders.json.tmp"), 0o700))
			},
		},
		{
			name: "the old list can't be replaced",
			arrange: func(t *testing.T, dir string) {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "folders.json", "held"), 0o700))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "namespaces")
			tt.arrange(t, dir)

			err := folderrecord.New(dir).Replace(map[domain.Namespace]folderrecord.Entry{})

			assert.Error(t, err)
		})
	}
}

func writes(
	content string,
) func(t *testing.T, path string) {
	return func(t *testing.T, path string) {
		t.Helper()
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
}
