package scratch

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScratch_Take(
	t *testing.T,
) {
	const limit = 4 << 10
	testCases := []struct {
		name    string
		content string
		ended   error
		want    error
	}{
		{name: "what fits", content: strings.Repeat("0", limit)},
		{name: "a file too large once unpacked", content: strings.Repeat("0", limit+1), want: ErrFull},
		{name: "nobody waits any more", content: "0", ended: context.Canceled, want: context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := scratchOf(t, limit, answering(tc.ended))
			pack, hash := packOf(t, tc.content)

			require.ErrorIs(t, s.Take(pack), tc.want)

			assert.Equal(t, tc.want == nil, s.HasEncodedObject(hash) == nil)
		})
	}
}

func TestScratch_Take_ADeltaThatGrowsTooLarge(
	t *testing.T,
) {
	const limit, base, copies = 4 << 10, "0123456789abcdef", 1 << 10
	s := scratchOf(t, limit, noEnd)
	copyAll := []byte{0x90, byte(len(base))}
	delta := binary.AppendUvarint(binary.AppendUvarint(nil, uint64(len(base))), uint64(len(base)*copies))
	delta = append(delta, bytes.Repeat(copyAll, copies)...)
	require.Less(t, len(delta), limit)

	err := s.Take(packWithDelta(t, base, delta))

	assert.ErrorIs(t, err, ErrFull)
	assert.ErrorContains(t, err, "one file of 16384 bytes")
}

func scratchOf(
	t *testing.T,
	limit int64,
	ended func() error,
) Scratch {
	t.Helper()
	s, err := New(t.TempDir(), limit, ended)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Remove()) })
	return s
}

func packWithDelta(
	t *testing.T,
	base string,
	delta []byte,
) *bytes.Buffer {
	t.Helper()
	pack := bytes.NewBufferString("PACK")
	require.NoError(t, binary.Write(pack, binary.BigEndian, []uint32{2, 2}))
	writeObject(t, pack, plumbing.BlobObject, nil, []byte(base))
	of := plumbing.ComputeHash(plumbing.BlobObject, []byte(base))
	writeObject(t, pack, plumbing.REFDeltaObject, of[:], delta)
	sum := sha1.Sum(pack.Bytes())
	pack.Write(sum[:])
	return pack
}

func writeObject(
	t *testing.T,
	pack *bytes.Buffer,
	kind plumbing.ObjectType,
	reference []byte,
	content []byte,
) {
	t.Helper()
	first := byte(kind)<<4 | byte(len(content)&0x0f)
	pack.WriteByte(first | 0x80)
	pack.Write(binary.AppendUvarint(nil, uint64(len(content)>>4)))
	pack.Write(reference)
	packed := zlib.NewWriter(pack)
	_, err := packed.Write(content)
	require.NoError(t, err)
	require.NoError(t, packed.Close())
}

func TestScratch_Take_WhatIsNoPack(
	t *testing.T,
) {
	s, err := New(t.TempDir(), 1<<20, noEnd)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Remove()) })

	assert.ErrorIs(t, s.Take(strings.NewReader("nothing of the kind")), packfile.ErrBadSignature)
}

func packOf(
	t *testing.T,
	content string,
) (*bytes.Buffer, plumbing.Hash) {
	t.Helper()
	from := memory.NewStorage()
	object := from.NewEncodedObject()
	object.SetType(plumbing.BlobObject)
	writer, err := object.Writer()
	require.NoError(t, err)
	_, err = writer.Write([]byte(content))
	require.NoError(t, err)
	hash, err := from.SetEncodedObject(object)
	require.NoError(t, err)
	var pack bytes.Buffer
	_, err = packfile.NewEncoder(&pack, from, false).Encode([]plumbing.Hash{hash}, 0)
	require.NoError(t, err)
	return &pack, hash
}
