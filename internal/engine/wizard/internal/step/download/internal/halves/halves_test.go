package halves_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download/internal/halves"
)

func leave(
	t *testing.T,
	paths ...string,
) {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}
}

func TestClaim_TheNextTryGetsTheSameFile(
	t *testing.T,
) {
	dst := filepath.Join(t.TempDir(), "tool")
	h := halves.New()
	first, release := h.Claim(dst, "spare")
	leave(t, first)
	release()

	second, release := h.Claim(dst, "spare")
	defer release()

	assert.Equal(t, first, second)
	assert.Equal(t, filepath.Dir(dst), filepath.Dir(first))
	assert.FileExists(t, first)
}

func TestClaim_WhileItIsInUse_GivesTheSpareAndRemovesIt(
	t *testing.T,
) {
	dir := t.TempDir()
	dst, spare := filepath.Join(dir, "tool"), filepath.Join(dir, "spare")
	h := halves.New()
	_, release := h.Claim(dst, spare)
	defer release()

	staged, releaseSpare := h.Claim(dst, spare)
	leave(t, spare, spare+config.MarkSuffix)
	releaseSpare()

	assert.Equal(t, spare, staged)
	assert.NoFileExists(t, spare)
	assert.NoFileExists(t, spare+config.MarkSuffix)
}

func TestSweep_RemovesTheHalvesNobodyUses(
	t *testing.T,
) {
	dir := t.TempDir()
	h := halves.New()
	old, release := h.Claim(filepath.Join(dir, "tool-v1"), "")
	release()
	inUse, release := h.Claim(filepath.Join(dir, "tool-v2"), "")
	defer release()
	other := filepath.Join(dir, "notes.txt")
	leave(t, old, old+config.MarkSuffix, inUse, inUse+config.MarkSuffix, other)

	h.Sweep(dir)

	assert.NoFileExists(t, old)
	assert.NoFileExists(t, old+config.MarkSuffix)
	assert.FileExists(t, inUse)
	assert.FileExists(t, inUse+config.MarkSuffix)
	assert.FileExists(t, other)
}

func TestSweep_AMissingFolderIsNothing(
	t *testing.T,
) {
	assert.NotPanics(t, func() { halves.New().Sweep(filepath.Join(t.TempDir(), "gone")) })
}
