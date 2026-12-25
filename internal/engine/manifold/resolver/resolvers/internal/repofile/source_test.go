package repofile

import (
	"context"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile/internal/scratch"
)

func TestSource_File_WhatIsThereIsNotFetched(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		limit int64
		want  string
		err   error
	}{
		{name: "up to the limit", limit: 8, want: "manifest"},
		{name: "over it", limit: 7, err: ErrFileTooLarge},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			room := roomOf(t)
			kept := keep(t, room, "manifest")

			content, err := (&source{room: room, limit: tc.limit}).file(context.Background(), kept)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, string(content))
		})
	}
}

func roomOf(
	t *testing.T,
) scratch.Scratch {
	t.Helper()
	room, err := scratch.New(t.TempDir(), 1<<20, context.Background().Err)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, room.Remove()) })
	return room
}

func keep(
	t *testing.T,
	room scratch.Scratch,
	content string,
) plumbing.Hash {
	t.Helper()
	object := room.NewEncodedObject()
	object.SetType(plumbing.BlobObject)
	writer, err := object.Writer()
	require.NoError(t, err)
	_, err = writer.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	kept, err := room.SetEncodedObject(object)
	require.NoError(t, err)
	return kept
}
