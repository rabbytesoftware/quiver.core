package part_test

import (
	"os"
	"path/filepath"
	"runtime"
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
		from    int64
		mayGrow bool
		secrets []string
		want    part.Part
	}{
		{name: "nothing yet"},
		{name: "from the start", printed: "one\ntwo\n", want: part.Part{Text: "one\ntwo\n", Next: 8}},
		{name: "the newest whole lines", printed: "first\nsecond\nlast\n", from: part.Newest, want: part.Part{Text: "last\n", Next: 18}},
		{name: "the newest of one long line", printed: "0123456789abc", from: part.Newest, want: part.Part{Text: "3456789abc", Next: 13}},
		{name: "the newest is the end of one long line", printed: "0123456789abc\n", from: part.Newest, want: part.Part{Text: "456789abc\n", Next: 14}},
		{name: "the newest when all fits", printed: "one\n", from: part.Newest, want: part.Part{Text: "one\n", Next: 4}},
		{name: "from an offset on", printed: "one\ntwo", from: 4, want: part.Part{Text: "two", Next: 7}},
		{name: "whole lines when there is more", printed: "one\ntwo\nthirteen\n", from: 4, want: part.Part{Text: "two\n", Next: 8}},
		{name: "nothing new", printed: "one\n", from: 4, want: part.Part{Next: 4}},
		{name: "a line that may go on is kept back", printed: "one\ntw", mayGrow: true, want: part.Part{Text: "one\n", Next: 4}},
		{name: "unless it is too long to wait for", printed: "0123456789", mayGrow: true, want: part.Part{Text: "012345678", Next: 9}},
		{name: "never within a letter", printed: "01234567€€", want: part.Part{Text: "01234567", Next: 8}},
		{name: "a secret from its middle on", printed: "my key1 is", from: 5, secrets: []string{"key1"}, want: part.Part{Text: " is", Next: 10}},
		{name: "a secret at the cut", printed: "012345key1789", secrets: []string{"key1"}, want: part.Part{Text: "012345", Next: 6}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "output.log")
			require.NoError(t, os.WriteFile(path, []byte(tc.printed), 0o600))

			got, err := part.Read(path, 0, tc.from, 10, tc.mayGrow, tc.secrets)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRead_NoCutShowsAnythingOfASecret(
	t *testing.T,
) {
	const printed = "aaaaaaaahunter22bbbbbbbbbbbbbhunter22cc"
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, []byte(printed), 0o600))

	for size := int64(1); size <= int64(len(printed)); size++ {
		shown, next := "", int64(0)
		for next < int64(len(printed)) {
			got, err := part.Read(path, 0, next, size, false, []string{"hunter22"})
			require.NoError(t, err)
			require.Greater(t, got.Next, next)
			shown, next = shown+got.Text, got.Next
		}
		assert.Equal(t, "aaaaaaaa[redacted]bbbbbbbbbbbbb[redacted]cc", shown, size)
	}
}

func TestRead_TheFreedBeginningIsNeverShown(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, append(make([]byte, 100), "one\ntwo\n"...), 0o600))
	testCases := []struct {
		name string
		from int64
		want part.Part
	}{
		{name: "from the start", want: part.Part{Text: "one\ntwo\n", Next: 8}},
		{name: "the newest", from: part.Newest, want: part.Part{Text: "one\ntwo\n", Next: 8}},
		{name: "from an offset on", from: 4, want: part.Part{Text: "two\n", Next: 8}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := part.Read(path, 100, tc.from, 10, false, []string{"hunter22"})

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRead_AProgramEmptiedItMeanwhile(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, []byte("new\n"), 0o600))

	got, err := part.Read(path, 0, 20, 10, true, []string{"hunter22"})

	require.NoError(t, err)
	assert.Empty(t, got.Text)
}

func TestRead_AFileThatIsGone(
	t *testing.T,
) {
	_, err := part.Read(filepath.Join(t.TempDir(), "gone"), 0, 0, 10, false, nil)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestRead_WhatCannotBeRead(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("a folder reads as empty on Windows")
	}

	_, err := part.Read(t.TempDir(), 0, 0, 10, false, nil)

	require.Error(t, err)
}
