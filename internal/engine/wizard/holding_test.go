package wizard_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func TestHolding_WhatIsClaimedIsCleared(
	t *testing.T,
) {
	folder := filepath.Join(t.TempDir(), "held")

	require.NoError(t, wizard.ClaimHolding(folder, "job-1 c1"))
	require.DirExists(t, folder)

	require.NoError(t, wizard.ClearHolding(folder))
	assert.NoDirExists(t, folder)
}
