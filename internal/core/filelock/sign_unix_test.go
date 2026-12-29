//go:build !windows

package filelock

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func recordLog(
	t *testing.T,
) *bytes.Buffer {
	t.Helper()
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	log := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	return log
}

func TestSign_ItCannotBeWritten_IsLogged(
	t *testing.T,
) {
	log := recordLog(t)
	path := filepath.Join(t.TempDir(), "core.lock")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	file, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	sign(file)

	assert.Contains(t, log.String(), "write who holds the lock")
}
