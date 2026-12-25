//go:build linux

package recording_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func runInto(
	t *testing.T,
	file *os.File,
	script string,
) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", script)
	cmd.Stdout, cmd.Stderr = file, file
	require.NoError(t, cmd.Run())
}

func TestTick_AScriptOpensItsOutputAnew_SaysThatItIsCut(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	runInto(t, file, "echo one; echo four")
	tick(t, rec)

	runInto(t, file, "echo warn >/dev/stderr; echo on")

	want := recording.Kept{Text: []byte("warn\non\n"), Next: 17, Truncated: true}
	assert.Equal(t, want, last(t, rec, everything))
	tick(t, rec)
	assert.Equal(t, want, last(t, rec, everything))
	text, from, err := rec.Read(9, 100)
	require.NoError(t, err)
	assert.Equal(t, "warn\non\n", string(text))
	assert.Equal(t, int64(9), from)
}
