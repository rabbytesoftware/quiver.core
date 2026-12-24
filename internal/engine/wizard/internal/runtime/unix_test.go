//go:build darwin || linux

package runtime

import (
	"bufio"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

	require.NoError(t, rt.End(t.Context(), domainRuntime.Process{ProcessID: proc.Identity()}, time.Millisecond))

	<-proc.Done()
}
