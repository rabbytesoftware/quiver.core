package download

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	firstPlace  = "/app/one"
	secondPlace = "/app/two"
)

func fileNamed(
	folder string,
) heldFile {
	return heldFile{folder: folder, owner: "job c1", url: "https://example.com/tool", checksum: "sum"}
}

func keptFile(
	t *testing.T,
	content string,
	destinations ...string,
) heldFile {
	t.Helper()
	held := fileNamed(t.TempDir())
	require.NoError(t, os.WriteFile(held.partial(), []byte(content), 0o600))
	require.NoError(t, held.keep(destinations))
	return held
}

func contentAt(
	t *testing.T,
	path string,
) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	return string(content)
}

func TestHeldFile_Name_ComesFromAddressAndChecksum(
	t *testing.T,
) {
	held := fileNamed("/held")
	otherOwner, otherChecksum, otherURL := held, held, held
	otherOwner.owner = "another job"
	otherChecksum.checksum = "other"
	otherURL.url = "https://example.com/other"

	assert.Equal(t, held.path(), otherOwner.path())
	assert.NotEqual(t, held.path(), otherChecksum.path())
	assert.NotEqual(t, held.path(), otherURL.path())
	assert.Equal(t, held.path()+".part", held.partial())
}

func TestHeldFile_Whole_OnlyForItsOwnerAndAsItWasKept(
	t *testing.T,
) {
	held := keptFile(t, "tool")
	size, whole := held.whole()
	assert.True(t, whole)
	assert.Equal(t, int64(len("tool")), size)

	stranger := held
	stranger.owner = "job c2"
	_, whole = stranger.whole()
	assert.False(t, whole)

	require.NoError(t, os.WriteFile(held.path(), []byte("longer than before"), 0o600))
	_, whole = held.whole()
	assert.False(t, whole)

	require.NoError(t, held.forget())
	_, whole = held.whole()
	assert.False(t, whole)
	assert.False(t, held.isThere())
}

func TestHeldFile_TakeTo_MovesItForTheLastUse(
	t *testing.T,
) {
	held := keptFile(t, "tool", firstPlace)
	require.NoError(t, held.promise([]string{secondPlace, firstPlace}))
	folder := t.TempDir()

	err := held.takeTo(t.Context(), filepath.Join(folder, "one"), firstPlace)
	require.NoError(t, err)
	assert.True(t, held.isThere())

	err = held.takeTo(t.Context(), filepath.Join(folder, "two"), secondPlace)
	require.NoError(t, err)
	assert.False(t, held.isThere())
	assert.Equal(t, "tool", contentAt(t, filepath.Join(folder, "one")))
	assert.Equal(t, "tool", contentAt(t, filepath.Join(folder, "two")))
}

func TestHeldFile_TakeTo_APlacePromisedTwice_IsServedTwice(
	t *testing.T,
) {
	held := keptFile(t, "tool", firstPlace)
	require.NoError(t, held.promise([]string{firstPlace, firstPlace}))
	require.NoError(t, held.promise([]string{firstPlace}))
	folder := t.TempDir()

	require.NoError(t, held.takeTo(t.Context(), filepath.Join(folder, "one"), firstPlace))
	assert.True(t, held.isThere())
	require.NoError(t, held.takeTo(t.Context(), filepath.Join(folder, "two"), firstPlace))

	assert.False(t, held.isThere())
	assert.Equal(t, "tool", contentAt(t, filepath.Join(folder, "one")))
	assert.Equal(t, "tool", contentAt(t, filepath.Join(folder, "two")))
}

func TestHeldFile_TakeTo_APlaceNobodyPromised_LeavesTheFile(
	t *testing.T,
) {
	held := keptFile(t, "tool", firstPlace)
	taken := filepath.Join(t.TempDir(), "taken")

	err := held.takeTo(t.Context(), taken, secondPlace)

	require.NoError(t, err)
	assert.Equal(t, "tool", contentAt(t, taken))
	_, whole := held.whole()
	assert.True(t, whole)
}

func TestHeldFile_TakeTo_ItCannotBeMoved_CopiesAndForgetsIt(
	t *testing.T,
) {
	held := keptFile(t, "tool", firstPlace)
	require.NoError(t, os.Remove(held.path()))
	require.NoError(t, os.WriteFile(held.path(), []byte("tool"), 0o600))
	inTheWay := filepath.Join(t.TempDir(), "taken")
	require.NoError(t, os.Mkdir(inTheWay, 0o750))

	err := held.takeTo(t.Context(), inTheWay, firstPlace)

	require.Error(t, err)
	assert.True(t, held.isThere())
}

func TestHeldFile_TakeTo_Fails(
	t *testing.T,
) {
	held := keptFile(t, "tool", firstPlace, secondPlace)

	err := held.takeTo(t.Context(), filepath.Join(t.TempDir(), "gone", "taken"), firstPlace)
	require.ErrorIs(t, err, fs.ErrNotExist)

	require.NoError(t, held.forget())
	err = held.takeTo(t.Context(), filepath.Join(t.TempDir(), "taken"), firstPlace)
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.ErrorIs(t, held.promise([]string{firstPlace}), fs.ErrNotExist)
}

func TestHeldFile_Keep_Fails(
	t *testing.T,
) {
	missing := fileNamed(t.TempDir())
	require.ErrorIs(t, missing.keep(nil), fs.ErrNotExist)

	sealed := fileNamed(t.TempDir())
	require.NoError(t, os.WriteFile(sealed.partial(), nil, 0o600))
	require.NoError(t, os.Mkdir(sealed.path()+sealSuffix, 0o750))
	require.Error(t, sealed.keep(nil))

	blocked := fileNamed(t.TempDir())
	require.NoError(t, os.WriteFile(blocked.partial(), nil, 0o600))
	require.NoError(t, os.Mkdir(blocked.path(), 0o750))
	require.Error(t, blocked.keep(nil))
}
