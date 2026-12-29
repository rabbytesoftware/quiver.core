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
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "output.log")
			require.NoError(t, os.WriteFile(path, []byte(tc.printed), 0o600))
			program, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
			require.NoError(t, err)
			t.Cleanup(func() { _ = program.Close() })

			removed, err := trim.ToTail(path, 10, 8)
			require.NoError(t, err)
			assert.Equal(t, int64(len(tc.printed)-len(tc.want)), removed)
			_, err = program.WriteString("next\n")
			require.NoError(t, err)

			left, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tc.want+"next\n", string(left))
		})
	}
}

func TestToTail_AFileThatIsGone(
	t *testing.T,
) {
	_, err := trim.ToTail(filepath.Join(t.TempDir(), "gone"), 1, 1)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestToTail_WhatCannotBeCut(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "file"), nil, 0o600))

	_, err := trim.ToTail(folder, -1, 0)

	require.Error(t, err)
}
