package yielding

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

func TestMove_AFileThatCannotBeRenamedIsCopied(
	t *testing.T,
) {
	d := newDesk(t)

	require.NoError(t, d.names.yielding(refuse).SetAside(t.Context(), models.Layout{}, d.owner))
	require.NoFileExists(t, d.name)
	require.NoError(t, d.giveBack(t, refuse))

	assert.Equal(t, "owner", d.content(t))
}

func TestMove_WhatStaysWhereItIs(
	t *testing.T,
) {
	testCases := []struct {
		name string
		make func(t *testing.T, from string)
		to   string
		err  error
	}{
		{"a folder", func(t *testing.T, from string) { require.NoError(t, os.Mkdir(from, 0o750)) }, "to", assert.AnError},
		{"what isn't there", func(*testing.T, string) {}, "to", assert.AnError},
		{"a file with nowhere to go", func(t *testing.T, from string) { require.NoError(t, os.WriteFile(from, nil, 0o600)) }, "gone/to", os.ErrNotExist},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			from, to := filepath.Join(folder, "from"), filepath.Join(folder, tc.to)
			tc.make(t, from)

			require.ErrorIs(t, (&names{}).yielding(refuse).move(from, to), tc.err)

			assert.NoFileExists(t, to)
		})
	}
}
