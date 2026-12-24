package vault

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

func TestPlace_Footprint(
	t *testing.T,
) {
	root := t.TempDir()
	makeFolders(t, root, []string{"a/b", "empty"})
	writeFile(t, filepath.Join(root, "own"), "12345")
	writeFile(t, filepath.Join(root, "a", "b", "others"), "123")
	tests := []struct {
		name      string
		given     place
		wantBytes int64
		wantFiles int
	}{
		{name: "a folder alone", given: place{path: root}, wantBytes: 8, wantFiles: 2},
		{name: "without the ones of others", given: place{path: root, inside: nested.Inside{"a", "a/b"}}, wantBytes: 5, wantFiles: 1},
		{name: "nothing in it", given: place{path: filepath.Join(root, "empty")}},
		{name: "not on disk", given: place{path: filepath.Join(root, "none")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bytes, files, err := tt.given.footprint(context.Background())

			require.NoError(t, err)
			assert.Equal(t, tt.wantBytes, bytes)
			assert.Equal(t, tt.wantFiles, files)
		})
	}
}

func TestPlace_Footprint_EndsWithItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := place{path: t.TempDir()}.footprint(ctx)

	assert.ErrorIs(t, err, context.Canceled)
}

func TestExistsExactly(
	t *testing.T,
) {
	root := t.TempDir()
	makeFolders(t, root, []string{"github.com/u/r@V1"})
	writeFile(t, filepath.Join(root, "file"), "")
	tests := []struct {
		rel       string
		want      bool
		wantAlone bool
	}{
		{rel: "github.com/u/r@V1", want: true, wantAlone: true},
		{rel: "github.com/u/r@v1"},
		{rel: "GitHub.com/u/r@V1", wantAlone: caseInsensitive(t, root)},
		{rel: "github.com/u/none"},
		{rel: "file/u/r@V1"},
	}
	for _, tt := range tests {
		t.Run(tt.rel, func(t *testing.T) {
			got, err := existsExactly(root, tt.rel)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantAlone, hasExactEntry(filepath.Join(root, filepath.FromSlash(tt.rel))))
		})
	}
}

func writeEmptyFiles(
	t *testing.T,
	dir string,
	names []string,
) {
	t.Helper()
	for _, name := range names {
		writeFile(t, filepath.Join(dir, name), "")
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
