package part_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/part"
)

func TestRead(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		printed string
		since   int64
		mayGrow bool
		want    part.Part
	}{
		{name: "nothing yet"},
		{name: "all of it", printed: "one\ntwo\n", want: part.Part{Text: "one\ntwo\n", Next: 8}},
		{name: "the newest whole lines", printed: "first\nsecond\nlast\n", want: part.Part{Text: "last\n", Next: 18}},
		{name: "the newest of one long line", printed: "0123456789abc", want: part.Part{Text: "3456789abc", Next: 13}},
		{name: "from an offset on", printed: "one\ntwo\n", since: 4, want: part.Part{Text: "two\n", Next: 8}},
		{name: "no more than fits", printed: "one\ntwo\nthree\nfour\n", since: 4, want: part.Part{Text: "two\nthree\n", Next: 14}},
		{name: "nothing new", printed: "one\n", since: 4, want: part.Part{Next: 4}},
		{name: "beyond the end", printed: "one\n", since: 99, want: part.Part{Text: "one\n", Next: 4, Reset: true}},
		{name: "a line that may go on is kept back", printed: "one\ntw", mayGrow: true, want: part.Part{Text: "one\n", Next: 4}},
		{name: "unless it is too long to wait for", printed: "0123456789", mayGrow: true, want: part.Part{Text: "0123456789", Next: 10}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "output.log")
			require.NoError(t, os.WriteFile(path, []byte(tc.printed), 0o600))

			got, err := part.Read(path, tc.since, 10, tc.mayGrow)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRead_WhatCannotBeRead(
	t *testing.T,
) {
	folder := t.TempDir()

	_, gone := part.Read(filepath.Join(folder, "gone"), 0, 10, false)
	_, unreadable := part.Read(folder, 0, 10, false)

	require.ErrorIs(t, gone, os.ErrNotExist)
	require.Error(t, unreadable)
}
