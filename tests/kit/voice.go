//go:build integration

package kit

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const nobodySpeaks = "nobody speaks any more\n"

type Voice struct {
	pipe  *os.File
	lines *bufio.Reader
}

func Listen(
	t *testing.T,
	gates string,
	name string,
) *Voice {
	t.Helper()
	pipe, err := os.OpenFile(filepath.Join(gates, name), os.O_RDWR, 0)
	require.NoError(t, err)
	v := &Voice{pipe: pipe, lines: bufio.NewReader(pipe)}
	t.Cleanup(func() {
		v.silence()
		_ = pipe.Close()
	})
	return v
}

func (v *Voice) Said(
	t *testing.T,
	tc *TypedClient,
	ns string,
	timeout time.Duration,
) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	changed, leave := tc.states.subscribe()
	defer leave()
	heard := make(chan string, 1)
	go func() { heard <- v.line() }()

	for isRunning(tc, ns) {
		line, isSaid := awaitWord(ctx, heard, changed)
		if isSaid {
			return line
		}
		require.NoError(t, ctx.Err(), "%s goes on in silence after %s", ns, timeout)
	}
	return v.last(t, heard)
}

func awaitWord(
	ctx context.Context,
	heard <-chan string,
	changed <-chan struct{},
) (line string, isSaid bool) {
	select {
	case line := <-heard:
		return line, true
	case <-changed:
		return "", false
	case <-ctx.Done():
		return "", false
	}
}

func (v *Voice) last(
	t *testing.T,
	heard <-chan string,
) string {
	t.Helper()
	v.silence()
	line := <-heard
	require.NotEqual(t, nobodySpeaks, line, "the run ended before anything was said")
	require.Equal(t, nobodySpeaks, v.line())
	return line
}

func (v *Voice) silence() {
	_, _ = io.WriteString(v.pipe, nobodySpeaks)
}

func (v *Voice) line() string {
	line, _ := v.lines.ReadString('\n')
	return line
}

func isRunning(
	tc *TypedClient,
	ns string,
) bool {
	rt, status := tc.Runtime(ns)
	return status == http.StatusOK && (rt.ActiveRun != nil || rt.SideRun != nil)
}
