//go:build darwin || linux

package runtime

import (
	"bufio"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const askPatience = time.Minute

func outOfPatience(
	every time.Duration,
) (<-chan time.Time, func()) {
	if every == askPatience {
		return everyTickAtOnce(0)
	}
	return everyTickAtOnce(every)
}

func TestEnd_IgnoresTheRequest_IsKilledAfterThePatience(
	t *testing.T,
) {
	rt, err := New(outOfPatience)
	require.NoError(t, err)
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()
	config := NewConfig([]string{"trap '' TERM; echo deaf; while :; do sleep 300; done"})
	config.ShellWrap = true
	config.Output = writer
	started := recorded(config)
	proc, err := rt.Start(t.Context(), config)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	_, err = bufio.NewReader(reader).ReadString('\n')
	require.NoError(t, err)

	require.NoError(t, rt.End(t.Context(), *started, askPatience))

	<-proc.Done()
}
