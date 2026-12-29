package trim_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/trim"
)

func TestToTail(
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

			removed, freed, err := trim.ToTail(path, 0, 10, 8, []string{"hunter22"})
			require.NoError(t, err)
			assert.Equal(t, int64(len(tc.printed)-len(tc.want)), removed)
			_, err = program.WriteString("next\n")
			require.NoError(t, err)

			left, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tc.want+"next\n", string(left[freed:]))
		})
	}
}

func TestToTail_AgainAndAgain(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "output.log")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	program := printingInto(t, path)

	start, freed := int64(0), int64(0)
	for _, line := range []string{"one\n", "two\n", "three\n", "four\n", "five\n", "six\n"} {
		_, err := program.WriteString(line)
		require.NoError(t, err)
		removed, nowFreed, err := trim.ToTail(path, freed, 10, 8, []string{"hunter22"})
		require.NoError(t, err)
		start, freed = start+removed, nowFreed
	}

	left, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "six\n", string(left[freed:]))
	assert.Equal(t, int64(len("one\ntwo\nthree\nfour\nfive\n")), start)
}

func TestToTail_AFileThatIsGone(
	t *testing.T,
) {
	_, _, err := trim.ToTail(filepath.Join(t.TempDir(), "gone"), 0, 1, 1, nil)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestToTail_WhatCannotBeCut(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "file"), nil, 0o600))

	_, _, err := trim.ToTail(folder, 0, -1, 0, nil)

	require.Error(t, err)
}
