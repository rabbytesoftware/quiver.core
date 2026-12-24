package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestCreate_NameIsTakenByAFolder_Fails(
	t *testing.T,
) {
	for _, taken := range []string{"_execute.log", "_execute.old", "_execute.json"} {
		t.Run(taken, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(folder, taken, "inside"), 0o700))

			_, _, err := recording.Create(folder, "_execute", "one", half)

			assert.ErrorContains(t, err, "recording: remove")
		})
	}
}

func TestTick_OlderHalfCannotBeWritten_StillEmptiesTheFile(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "_execute.tmp", "inside"), 0o700))
	write(t, file, "0123456789ab")

	require.ErrorContains(t, rec.Tick(), "recording: older half")
	write(t, file, "after")

	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("after"), Next: 17, Dropped: true}, kept(t, rec))
}

func TestLoad_OlderHalfLeadsOutside_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	if err := os.Symlink(os.TempDir(), filepath.Join(folder, "_execute.old")); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}

	_, err := recording.Load(folder, "_execute", half)

	assert.ErrorContains(t, err, "recording: size")
}
