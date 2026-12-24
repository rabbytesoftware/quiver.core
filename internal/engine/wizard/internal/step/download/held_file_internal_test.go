package download

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func keptFile(
	t *testing.T,
	content string,
) heldFile {
	t.Helper()
	held := heldFile{folder: t.TempDir(), url: "https://example.com/tool", checksum: "sum"}
	require.NoError(t, os.WriteFile(held.partial(), []byte(content), 0o600))
	require.NoError(t, held.keep())
	return held
}

func TestHeldFile_Name_ComesFromAddressAndChecksum(
	t *testing.T,
) {
	held := heldFile{folder: "/held", url: "https://example.com/tool", checksum: "sum"}

	assert.Equal(t, held.path(), heldFile{folder: "/held", url: "https://example.com/tool", checksum: "sum"}.path())
	assert.NotEqual(t, held.path(), heldFile{folder: "/held", url: "https://example.com/tool", checksum: "other"}.path())
	assert.NotEqual(t, held.path(), heldFile{folder: "/held", url: "https://example.com/other", checksum: "sum"}.path())
	assert.Equal(t, held.path()+".part", held.partial())
}

func TestHeldFile_PlaceAt_CopiesWhenItCannotLink(
	t *testing.T,
) {
	held := keptFile(t, "tool")
	taken := filepath.Join(t.TempDir(), "taken")
	require.NoError(t, os.WriteFile(taken, []byte("something longer"), 0o600))

	copied, err := held.placeAt(taken)

	require.NoError(t, err)
	assert.True(t, copied)
	got, err := os.ReadFile(taken)
	require.NoError(t, err)
	assert.Equal(t, "tool", string(got))
}

func TestHeldFile_PlaceAt_Fails(
	t *testing.T,
) {
	held := keptFile(t, "tool")

	_, err := held.placeAt(filepath.Join(t.TempDir(), "gone", "taken"))
	require.ErrorIs(t, err, fs.ErrNotExist)

	require.NoError(t, os.Remove(held.path()))
	_, err = held.placeAt(filepath.Join(t.TempDir(), "taken"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestHeldFile_Keep_Fails(
	t *testing.T,
) {
	missing := heldFile{folder: t.TempDir(), url: "https://example.com/tool"}
	require.ErrorIs(t, missing.keep(), fs.ErrNotExist)

	sealed := heldFile{folder: t.TempDir(), url: "https://example.com/tool"}
	require.NoError(t, os.WriteFile(sealed.partial(), nil, 0o600))
	require.NoError(t, os.Mkdir(sealed.path()+sealSuffix, 0o750))
	require.Error(t, sealed.keep())

	blocked := heldFile{folder: t.TempDir(), url: "https://example.com/tool"}
	require.NoError(t, os.WriteFile(blocked.partial(), nil, 0o600))
	require.NoError(t, os.Mkdir(blocked.path(), 0o750))
	require.Error(t, blocked.keep())
}

func TestTakeHeld_ACopyIsCheckedAgain(
	t *testing.T,
) {
	held := keptFile(t, "tool")
	taken := filepath.Join(t.TempDir(), "taken")
	require.NoError(t, os.WriteFile(taken, nil, 0o600))

	err := takeHeld(t.Context(), source{url: held.url, checksum: held.checksum}, held, taken)

	require.ErrorIs(t, err, ErrChecksumMismatch)
}
