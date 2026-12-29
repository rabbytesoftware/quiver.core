package resolvers

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const largeOnceUnpacked = 64 << 10

func TestGitFetcher_AFileThatIsLargeOnceUnpacked(
	t *testing.T,
) {
	requireGit(t)
	dir := t.TempDir()
	gitCLI(t, dir, "init", "-q", "-b", "main")
	writeFile(t, dir, "arrow.yaml", []byte("manifest"))
	writeFile(t, dir, "zeros", bytes.Repeat([]byte("0"), largeOnceUnpacked))
	gitCLI(t, dir, "add", ".")
	gitCLI(t, dir, "commit", "-q", "-m", "one")
	url := serveRepository(t, dir)
	testCases := []struct {
		name  string
		limit uint64
		want  string
		err   error
	}{
		{name: "one byte over the limit", limit: largeOnceUnpacked - 1, err: ErrRepositoryTooLarge},
		{name: "at the limit", limit: largeOnceUnpacked, want: "manifest"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			folder := t.TempDir()

			content, _, err := (&gitFetcher{folder: folder, limit: largeOnceUnpacked, unpacked: tc.limit}).
				fetchFile(context.Background(), url, "", []string{"arrow.yaml"})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, string(content))
			assertEmpty(t, folder)
		})
	}
}

func packed(
	t *testing.T,
	kind plumbing.ObjectType,
	reference []byte,
	content []byte,
) []byte {
	t.Helper()
	size := len(content)
	entry := bytes.NewBuffer([]byte{0x80 | byte(kind)<<4 | byte(size&15)})
	entry.Write(binary.AppendUvarint(nil, uint64(size>>4)))
	entry.Write(reference)
	compressed := zlib.NewWriter(entry)
	_, err := compressed.Write(content)
	require.NoError(t, err)
	require.NoError(t, compressed.Close())
	return entry.Bytes()
}

func packWithDelta(
	t *testing.T,
	base []byte,
	result []byte,
) []byte {
	t.Helper()
	hash := plumbing.ComputeHash(plumbing.BlobObject, base)
	pack := slices.Concat(
		[]byte("PACK\x00\x00\x00\x02\x00\x00\x00\x02"),
		packed(t, plumbing.BlobObject, nil, base),
		packed(t, plumbing.REFDeltaObject, hash[:], packfile.DiffDelta(base, result)),
	)
	checksum := sha1.Sum(pack)
	return append(pack, checksum[:]...)
}

func TestIncomingPack_ADeltaCountsAsWhatItMakes(
	t *testing.T,
) {
	base := noise(t)[:largeOnceUnpacked/4]
	result := bytes.Repeat(base, 4)
	testCases := []struct {
		name  string
		limit uint64
		err   error
	}{
		{name: "one byte over the limit", limit: largeOnceUnpacked - 1, err: ErrRepositoryTooLarge},
		{name: "at the limit", limit: largeOnceUnpacked},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			folder := madeFolder(t, t.TempDir(), largeOnceUnpacked, context.Background().Err)
			storage := &cloneStorage{Storage: filesystem.NewStorage(folder, cache.NewObjectLRUDefault()), folder: folder, limit: tc.limit}

			err := packfile.WritePackfileToObjectStorage(storage, bytes.NewReader(packWithDelta(t, base, result)))

			require.ErrorIs(t, err, tc.err)
			isThere := storage.HasEncodedObject(plumbing.ComputeHash(plumbing.BlobObject, result)) == nil
			assert.Equal(t, tc.err == nil, isThere)
			assert.NoError(t, folder.remove())
		})
	}
}
