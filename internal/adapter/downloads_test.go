package adapter

import (
	"bytes"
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

func setAsideFrom(
	t *testing.T,
	events string,
	file string,
) [][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(events, file+damagedMark+"*"))
	require.NoError(t, err)
	kept := make([][]byte, 0, len(paths))
	for _, path := range paths {
		content, err := os.ReadFile(filepath.Clean(path))
		require.NoError(t, err)
		kept = append(kept, content)
	}
	return kept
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

			assert.Equal(t, [][]byte{garbage}, setAsideFrom(t, events, tc.damaged))
		})
	}
}

func TestNew_ASecondDamagedDownloadsFile_LeavesTheFirstOne(
	t *testing.T,
) {
	first, second := bytes.Repeat([]byte{0xff}, 4096), bytes.Repeat([]byte{0xfe}, 4096)
	home, events := homeWithADownload(t)
	for _, garbage := range [][]byte{first, second} {
		require.NoError(t, os.WriteFile(filepath.Join(events, downloadsFile), garbage, 0o600))
		assert.Empty(t, storedFacts(t, home))
	}

	assert.Equal(t, [][]byte{first, second}, setAsideFrom(t, events, downloadsFile))
}

func TestNew_ADownloadsFileThatCannotBeChecked_IsAnErrorAndStays(
	t *testing.T,
) {
	for _, file := range []string{downloadsFile, downloadsSnapshotsFile} {
		t.Run(file, func(t *testing.T) {
			home, events := homeWithADownload(t)
			require.NoError(t, os.Remove(filepath.Join(events, file)))
			require.NoError(t, os.Mkdir(filepath.Join(events, file), 0o750))

			_, err := New(WithHomeDir(home))

			require.ErrorContains(t, err, "adapter: check the stored downloads:")
			assert.DirExists(t, filepath.Join(events, file))
		})
	}
}

func TestRenewDownload_StartsWithEmptyStores(
	t *testing.T,
) {
	home, events := homeWithADownload(t)
	c, err := New(WithHomeDir(home))
	require.NoError(t, err)

	require.NoError(t, c.RenewDownload(assert.AnError))

	facts, err := c.Download.Events.ReadFrom(t.Context(), storedDownload, 0)
	require.NoError(t, err)
	assert.Empty(t, facts)
	assert.Len(t, setAsideFrom(t, events, downloadsFile), 1)
	require.NoError(t, c.Close())
}

func TestRenewDownload_FilesThatCannotBeSetAside_AreAnError(
	t *testing.T,
) {
	c := &Container{eventsPath: "\x00"}

	err := c.RenewDownload(assert.AnError)

	assert.ErrorContains(t, err, "adapter: set the stored downloads aside:")
}

func TestRenewDownload_AFolderThatIsGone_IsAnError(
	t *testing.T,
) {
	c := &Container{eventsPath: filepath.Join(t.TempDir(), "gone")}

	err := c.RenewDownload(assert.AnError)

	assert.ErrorContains(t, err, "adapter: download event store:")
}
