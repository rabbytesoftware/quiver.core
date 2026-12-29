//go:build integration && (darwin || linux)

package kit

import (
	"errors"
	"os"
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
	t.Cleanup(func() { h.leaveNobodyWaiting(t) })
	return h
}

func (h HeldStep) leaveNobodyWaiting(
	t *testing.T,
) {
	t.Helper()
	letGo, begun := openBothEnds(t, h.letGo), openBothEnds(t, h.begun)
	require.NoError(t, errors.Join(begun.Close(), letGo.Close()))
}

func openBothEnds(
	t *testing.T,
	pipe string,
) *os.File {
	t.Helper()
	both, err := os.OpenFile(pipe, os.O_RDWR|syscall.O_NONBLOCK, pipeMode)
	require.NoError(t, err)
	return both
}
