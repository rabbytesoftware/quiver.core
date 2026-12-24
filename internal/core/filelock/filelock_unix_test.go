//go:build !windows

package filelock

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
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

func TestJudge(
	t *testing.T,
) {
	tests := map[string]struct {
		err    error
		want   error
		logged string
	}{
		"held":               {err: syscall.EWOULDBLOCK, want: ErrHeld},
		"broken off":         {err: syscall.EINTR, want: ErrHeld},
		"no locks here":      {err: syscall.ENOTSUP, logged: "/share/core.lock"},
		"locks not accepted": {err: syscall.EINVAL, logged: "/share/core.lock"},
		"another failure":    {err: syscall.EIO, want: syscall.EIO},
		"taken":              {},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			log := recordLog(t)

			err := judge("/share/core.lock", tc.err)

			require.ErrorIs(t, err, tc.want)
			assert.Contains(t, log.String(), tc.logged)
			assert.Equal(t, tc.logged == "", log.Len() == 0)
		})
	}
}

func TestSign_ItCannotBeWritten_IsLogged(
	t *testing.T,
) {
	log := recordLog(t)
	path := filepath.Join(t.TempDir(), "core.lock")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	file, err := os.Open(path) // #nosec G304 -- a temp file this test owns
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	sign(file)

	assert.Contains(t, log.String(), "write who holds the lock")
}
