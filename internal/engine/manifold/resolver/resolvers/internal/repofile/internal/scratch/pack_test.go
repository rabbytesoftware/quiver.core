package scratch

import (
	"bytes"
	"context"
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
			s, err := New(t.TempDir(), limit, func() error { return tc.ended })
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, s.Remove()) })
			pack, hash := packOf(t, tc.content)

			require.ErrorIs(t, s.Take(pack), tc.want)

			assert.Equal(t, tc.want == nil, s.HasEncodedObject(hash) == nil)
		})
	}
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
