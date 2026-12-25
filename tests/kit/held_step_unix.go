//go:build integration && (darwin || linux)

package kit

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

const pipeMode = 0o600

func NewHeldStep(
	t *testing.T,
) HeldStep {
	t.Helper()
	folder := t.TempDir()
	h := HeldStep{begun: filepath.Join(folder, "begun"), letGo: filepath.Join(folder, "let-go")}
	require.NoError(t, syscall.Mkfifo(h.begun, pipeMode))
	require.NoError(t, syscall.Mkfifo(h.letGo, pipeMode))
	return h
}
