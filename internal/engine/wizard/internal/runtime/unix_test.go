//go:build darwin || linux

package runtime

import (
	"bufio"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnd_IgnoresTheRequest_IsKilledAfterThePatience(
	t *testing.T,
) {
	rt := newRuntime(t)
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()
	config := NewConfig([]string{"trap '' TERM; echo deaf; while :; do sleep 300; done"})
	config.ShellWrap = true
	config.Output = writer
	proc, err := rt.Start(t.Context(), config)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	_, err = bufio.NewReader(reader).ReadString('\n')
	require.NoError(t, err)

	require.NoError(t, rt.End(t.Context(), proc.Started(), time.Millisecond))

	<-proc.Done()
}
