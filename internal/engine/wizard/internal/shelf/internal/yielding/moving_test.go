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
		make func(from string) error
		to   string
		err  error
	}{
		{"a folder", func(from string) error { return os.Mkdir(from, 0o750) }, "to", assert.AnError},
		{"what isn't there", func(string) error { return nil }, "to", assert.AnError},
		{"a file with nowhere to go", func(from string) error { return os.WriteFile(from, nil, 0o600) }, "gone/to", os.ErrNotExist},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			from, to := filepath.Join(folder, "from"), filepath.Join(folder, tc.to)
			require.NoError(t, tc.make(from))

			require.ErrorIs(t, (&names{}).yielding(refuse).move(from, to), tc.err)

			assert.NoFileExists(t, to)
		})
	}
}
