package adapter

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

const storedDownload = "events:local"

func homeWithADownload(
	t *testing.T,
) (home, events string) {
	t.Helper()
	home = t.TempDir()
	events, err := paths.EventsAt(home)
	require.NoError(t, err)
	c, err := New(WithHomeDir(home))
	require.NoError(t, err)
	require.NoError(t, c.Download.Events.Atomically(t.Context(), func(tx asynxModels.Tx) error {
		return tx.Append(t.Context(), storedDownload, 1, []byte("fact"))
	}))
	require.NoError(t, c.Close())
	return home, events
}

func storedFacts(
	t *testing.T,
	home string,
) [][]byte {
	t.Helper()
	c, err := New(WithHomeDir(home))
	require.NoError(t, err)
	facts, err := c.Download.Events.ReadFrom(t.Context(), storedDownload, 0)
	require.NoError(t, err)
	require.NoError(t, c.Close())
	return facts
}

func TestNew_ADamagedDownloadsFile_IsSetAsideAndTheRestIsKept(
	t *testing.T,
) {
	garbage := bytes.Repeat([]byte{0xff}, 4096)
	testCases := []struct {
		name    string
		damaged string
		facts   int
	}{
		{"the facts", downloadsFile, 0},
		{"the snapshots", downloadsSnapshotsFile, 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			home, events := homeWithADownload(t)
			require.NoError(t, os.WriteFile(filepath.Join(events, tc.damaged), garbage, 0o600))

			assert.Len(t, storedFacts(t, home), tc.facts)

			kept, err := os.ReadFile(filepath.Join(events, tc.damaged+damagedSuffix))
			require.NoError(t, err)
			assert.Equal(t, garbage, kept)
		})
	}
}

func TestNew_ADownloadsFileThatCannotBeSetAside_IsAnError(
	t *testing.T,
) {
	home, events := homeWithADownload(t)
	require.NoError(t, os.WriteFile(filepath.Join(events, downloadsFile), bytes.Repeat([]byte{0xff}, 4096), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(events, downloadsFile+damagedSuffix, "full"), 0o750))

	_, err := New(WithHomeDir(home))

	assert.ErrorContains(t, err, "adapter: set the stored downloads aside:")
}

func TestRenewDownload_StartsWithEmptyStores(
	t *testing.T,
) {
	home, _ := homeWithADownload(t)
	c, err := New(WithHomeDir(home))
	require.NoError(t, err)

	require.NoError(t, c.RenewDownload(errors.New("unreadable")))

	facts, err := c.Download.Events.ReadFrom(t.Context(), storedDownload, 0)
	require.NoError(t, err)
	assert.Empty(t, facts)
	require.NoError(t, c.Close())
}

func TestRenewDownload_AFileThatCannotBeSetAside_IsAnError(
	t *testing.T,
) {
	home, events := homeWithADownload(t)
	c, err := New(WithHomeDir(home))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(events, downloadsFile+damagedSuffix, "full"), 0o750))

	err = c.RenewDownload(errors.New("unreadable"))

	assert.ErrorContains(t, err, "adapter: set the stored downloads aside:")
}
