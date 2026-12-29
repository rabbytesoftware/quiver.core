//go:build !windows

package flock

import (
	"bytes"
	"log/slog"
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
		taken  bool
		want   error
		logged string
	}{
		"held":               {err: syscall.EWOULDBLOCK},
		"broken off":         {err: syscall.EINTR},
		"no locks here":      {err: syscall.ENOTSUP, taken: true, logged: "/share/core.lock"},
		"locks not accepted": {err: syscall.EINVAL, taken: true, logged: "/share/core.lock"},
		"another failure":    {err: syscall.EIO, want: syscall.EIO},
		"taken":              {taken: true},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			log := recordLog(t)

			taken, err := judge("/share/core.lock", tc.err)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.taken, taken)
			assert.Contains(t, log.String(), tc.logged)
			assert.Equal(t, tc.logged == "", log.Len() == 0)
		})
	}
}
