package workfs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runsFrom(
	used string,
) InUse {
	return func(
		_ context.Context,
		folder string,
	) bool {
		return filepath.Base(folder) == used
	}
}

func TestBeforeAside_IsWhereItWasStarted(
	t *testing.T,
) {
	tests := map[string]string{
		"in its place":   "tool/bin/tool",
		"set aside":      ".tool.quiver-old/bin/tool",
		"the second one": ".tool.quiver-old2/bin/tool",
	}
	for name, path := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, filepath.Join("work", "tool", "bin", "tool"), BeforeAside(filepath.Join("work", filepath.FromSlash(path))))
		})
	}
	assert.Equal(t, filepath.Join("work", ".hidden", "tool"), BeforeAside(filepath.Join("work", ".hidden", "tool")))
}

func TestAsides_WhatRunsStaysAndTheRestGoes(
	t *testing.T,
) {
	folder := t.TempDir()
	place := filepath.Join(folder, "tool")
	assert.Equal(t, filepath.Join(folder, "tool.quiver-old"), Aside(place))
	aside := HiddenAside(place)
	assert.Equal(t, filepath.Join(folder, ".tool.quiver-old"), aside)

	require.NoError(t, os.MkdirAll(place, 0o700))
	isUsed := func(
		_ context.Context,
		_ string,
	) bool {
		return true
	}

	require.NoError(t, Retire(t.Context(), aside, isUsed, os.Rename), "nothing is set aside")
	for range 2 {
		require.NoError(t, os.MkdirAll(aside, 0o700))
		require.NoError(t, Retire(t.Context(), aside, isUsed, os.Rename))
	}
	left, err := allAsides(aside)
	require.NoError(t, err)
	assert.Equal(t, []string{aside + "2", aside + "3"}, left)

	require.NoError(t, Retire(t.Context(), aside, runsFrom(".tool.quiver-old3"), os.Rename))
	left, err = allAsides(aside)
	require.NoError(t, err)
	assert.Equal(t, []string{aside + "3"}, left)
	assert.Equal(t, aside+"2", FreeAside(aside))
	assert.DirExists(t, place)
}

func TestRetire_WhatCannotBeRenamed_IsTold(
	t *testing.T,
) {
	aside := filepath.Join(t.TempDir(), ".tool.quiver-old")
	require.NoError(t, os.Mkdir(aside, 0o700))

	err := Retire(t.Context(), aside, runsFrom(filepath.Base(aside)), func(
		_ string,
		_ string,
	) error {
		return assert.AnError
	})

	assert.ErrorIs(t, err, assert.AnError)
}

func TestClearAll_WhatCannotBeReadOrRemoved(
	t *testing.T,
) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	good := filepath.Join(filepath.Dir(file), "good")
	require.NoError(t, os.Mkdir(good, 0o700))

	assert.NoError(t, clearAll(t.Context(), filepath.Join(file+"-missing", "tool"), runsFrom("")))
	assert.ErrorContains(t, Clear(t.Context(), []string{good + "/.", good}, runsFrom("")), "remove ")
	assert.NoDirExists(t, good)
}
