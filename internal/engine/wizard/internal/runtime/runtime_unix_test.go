//go:build darwin || linux

package runtime

import (
	"bufio"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

func TestLiving_TheFirstProcessIsGone_NamesOneItStarted(
	t *testing.T,
) {
	rt := newRuntime(t)
	config := NewConfig([]string{"sleep 300 & exit 0"})
	config.ShellWrap = true
	first := recorded(config)
	proc, err := rt.Start(t.Context(), config)
	require.NoError(t, err)
	members := make(chan *domainRuntime.Process, 1)

	require.NoError(t, proc.Wait(t.Context(), func(
		process domainRuntime.Process,
	) {
		members <- rt.Living(*first)
		require.NoError(t, rt.End(t.Context(), process, time.Minute))
	}))

	member := <-members
	require.NotNil(t, member)
	assert.NotEqual(t, first.PID, member.PID)
	assert.Equal(t, first.ProcessID, member.First)
	assert.Nil(t, rt.Living(*first))
	assert.Nil(t, rt.Living(domainRuntime.Process{}))
}
