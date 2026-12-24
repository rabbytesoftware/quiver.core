package strategies

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func keptPartial(
	t *testing.T,
	content string,
	mark string,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.part")
	require.NoError(t, os.WriteFile(path, []byte(content), partialMode))
	require.NoError(t, os.WriteFile(path+markSuffix, []byte(mark), partialMode))
	return path
}

func TestPartialAt(
	t *testing.T,
) {
	marked := keptPartial(t, "half", `"1"`)
	unmarked := keptPartial(t, "half", "")
	missing := filepath.Join(t.TempDir(), "file.part")
	testCases := []struct {
		name string
		path string
		want partial
	}{
		{"a half with its mark", marked, partial{path: marked, size: 4, mark: `"1"`}},
		{"a half without a mark starts over", unmarked, partial{path: unmarked}},
		{"nothing yet", missing, partial{path: missing}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, partialAt(tc.path))
		})
	}
}

func TestPartial_Open_StartsOverWithoutTheOldMark(
	t *testing.T,
) {
	path := keptPartial(t, "half", `"1"`)

	file, err := partialAt(path).open(0, "")

	require.NoError(t, err)
	require.NoError(t, file.Close())
	assert.Equal(t, partial{path: path}, partialAt(path))
	assert.NoFileExists(t, path+markSuffix)
}

func TestPartial_Open_AMarkThatCannotBeForgotten_IsAnError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "file.part")
	require.NoError(t, os.MkdirAll(filepath.Join(path+markSuffix, "inside"), 0o750))

	_, err := partialAt(path).open(0, `"1"`)

	assert.ErrorContains(t, err, "forget the mark:")
}

func TestDiscardPartial(
	t *testing.T,
) {
	path := keptPartial(t, "half", `"1"`)

	require.NoError(t, DiscardPartial(path))
	assert.NoFileExists(t, path)
	assert.NoFileExists(t, path+markSuffix)
	require.NoError(t, DiscardPartial(path), "there is nothing left to remove")
}

func TestDiscardPartial_SaysWhatItCouldNotRemove(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "file.part")
	require.NoError(t, os.MkdirAll(filepath.Join(path, "inside"), 0o750))

	require.Error(t, DiscardPartial(path))
}

func TestResumableMarkOf_AnEncodedAnswerCannotBeContinued(
	t *testing.T,
) {
	header := http.Header{"Etag": {`"1"`}}
	assert.Equal(t, `"1"`, resumableMarkOf(header))

	header.Set("Content-Encoding", "gzip")
	assert.Empty(t, resumableMarkOf(header))
}

func TestMarkOf(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		header http.Header
		want   string
	}{
		{"a strong mark", http.Header{"Etag": {`"1"`}, "Last-Modified": {"Mon"}}, `"1"`},
		{"a weak mark cannot continue a file", http.Header{"Etag": {`W/"1"`}, "Last-Modified": {"Mon"}}, "Mon"},
		{"no mark", http.Header{}, ""},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markOf(tc.header))
		})
	}
}
