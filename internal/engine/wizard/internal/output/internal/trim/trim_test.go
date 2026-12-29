package trim_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/trim"
)

func cut(
	t *testing.T,
	path string,
	freed int64,
) (nowFreed, from int64) {
	t.Helper()
	from, err := trim.TailFrom(path, freed, 10, 8, []string{"hunter22"})
	require.NoError(t, err)
	if from == freed {
		return freed, from
	}
	require.NoError(t, trim.DropBefore(path, from))
	return trim.FreedBy(from), from
}

func TestTrim(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		printed string
		want    string
	}{
		{name: "nothing printed"},
		{name: "at the limit", printed: "one\ntwo\nxx", want: "one\ntwo\nxx"},
		{name: "over it, from the start of a line on", printed: "one\ntwo\nthree\n", want: "three\n"},
		{name: "over it, in one long line", printed: strings.Repeat("x", 30), want: strings.Repeat("x", 8)},
		{name: "over it, at the end of one long line", printed: strings.Repeat("x", 30) + "\n", want: strings.Repeat("x", 7) + "\n"},
		{name: "over it, never within a secret", printed: "xxxxhunter22yyyyy", want: "yyyyy"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "output.log")
			require.NoError(t, os.WriteFile(path, []byte(tc.printed), 0o600))
			program := printingInto(t, path)

			freed, from := cut(t, path, 0)
			assert.Equal(t, int64(len(tc.printed)-len(tc.want)), from)
			_, err := program.WriteString("next\n")
			require.NoError(t, err)

			left, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tc.want+"next\n", string(left[freed:]))
		})
	}
}

func TestTrim_AgainAndAgain(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	program := printingInto(t, path)

	start, freed := int64(0), int64(0)
	for _, line := range []string{"one\n", "two\n", "three\n", "four\n", "five\n", "six\n"} {
		_, err := program.WriteString(line)
		require.NoError(t, err)
		nowFreed, from := cut(t, path, freed)
		start, freed = start+from-freed, nowFreed
	}

	left, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "six\n", string(left[freed:]))
	assert.Equal(t, int64(len("one\ntwo\nthree\nfour\nfive\n")), start)
}

func TestTrim_WhatCannotBeCut(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "file"), nil, 0o600))
	gone := filepath.Join(folder, "gone")

	_, goneErr := trim.TailFrom(gone, 0, 1, 1, nil)

	require.ErrorIs(t, goneErr, os.ErrNotExist)
	require.ErrorIs(t, trim.DropBefore(gone, 1), os.ErrNotExist)
	require.Error(t, trim.DropBefore(folder, 1))
	require.Error(t, trim.DropBefore(filepath.Join(folder, "file"), -1))
}

func TestTailFrom_WhatCannotBeRead(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("a folder reads as empty on Windows")
	}

	_, err := trim.TailFrom(t.TempDir(), 0, -1, 1, nil)

	require.Error(t, err)
}

func TestToNothing(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, []byte("0123456789"), 0o600))

	require.NoError(t, trim.ToNothing(path, 10))
	kept, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, trim.ToNothing(path, 9))
	left, err := os.ReadFile(path)
	require.NoError(t, err)

	assert.Equal(t, "0123456789", string(kept))
	assert.Empty(t, strings.Trim(string(left), "\x00"))
	assert.ErrorIs(t, trim.ToNothing(path+".gone", 9), os.ErrNotExist)
}
