//go:build darwin || linux

package process

import (
	"bufio"
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

type group struct {
	proc    Process
	child   int
	printed *bufio.Reader
}

func startGroup(
	t *testing.T,
	ctx context.Context,
	command string,
) group {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	config := models.NewConfig([]string{command})
	config.ShellWrap = true
	config.Output = writer
	proc, err := newProcess(ctx, config)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	t.Cleanup(func() { _ = syscall.Kill(-proc.PID(), syscall.SIGKILL) })

	printed := bufio.NewReader(reader)
	line, err := printed.ReadString('\n')
	require.NoError(t, err)
	child, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)
	require.NotEqual(t, proc.PID(), child)
	return group{proc: proc, child: child, printed: printed}
}

func requireAllGone(
	t *testing.T,
	g group,
) {
	t.Helper()
	_, err := io.Copy(io.Discard, g.printed)
	require.NoError(t, err)
	<-g.proc.Done()
	assert.False(t, isAlive(g.proc.PID()))
}

func TestGroup_EveryWayToEndIt_ReachesTheChildToo(
	t *testing.T,
) {
	const waiting = "sleep 300 & echo $!; wait"
	testCases := []struct {
		name string
		end  func(context.CancelFunc, Process) error
	}{
		{"kill", func(
			_ context.CancelFunc,
			proc Process,
		) error {
			return proc.Kill(context.Background())
		}},
		{"graceful signal", func(
			_ context.CancelFunc,
			proc Process,
		) error {
			return SignalPID(context.Background(), proc.PID(), domainstep.SignalKindGraceful)
		}},
		{"cancelled context", func(
			cancel context.CancelFunc,
			_ Process,
		) error {
			cancel()
			return nil
		}},
		{"end", func(
			_ context.CancelFunc,
			proc Process,
		) error {
			return End(context.Background(), proc.PID(), time.Minute, time.Tick(time.Millisecond))
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			g := startGroup(t, ctx, waiting)

			require.NoError(t, tc.end(cancel, g.proc))

			requireAllGone(t, g)
		})
	}
}

func TestEnd_LeaderIsGone_EndsWhatIsLeft(
	t *testing.T,
) {
	g := startGroup(t, t.Context(), "sleep 300 & echo $!")
	<-g.proc.Done()
	require.True(t, isAlive(g.child))

	require.NoError(t, End(t.Context(), g.proc.PID(), time.Minute, time.Tick(time.Millisecond)))

	requireAllGone(t, g)
}

func TestEnd_IgnoresTheRequest_IsKilledAfterThePatience(
	t *testing.T,
) {
	g := startGroup(t, t.Context(), "trap '' TERM; sleep 300 & echo $!; wait")

	require.NoError(t, End(t.Context(), g.proc.PID(), time.Millisecond, time.Tick(time.Millisecond)))

	requireAllGone(t, g)
}

func TestEnd_NothingThere_IsDone(
	t *testing.T,
) {
	proc := startTestProcess(t, "true")
	<-proc.Done()

	assert.NoError(t, End(t.Context(), proc.PID(), time.Minute, nil))
	assert.Error(t, End(t.Context(), 0, time.Minute, nil))
}

func TestSignal_ProcessThatLeadsNoGroup_ReachesOnlyThatProcess(
	t *testing.T,
) {
	g := startGroup(t, t.Context(), "exec 2>/dev/null; sleep 300 & echo $!; wait; echo parent lives")

	require.NoError(t, SignalPID(t.Context(), g.child, domainstep.SignalKindGraceful))

	line, err := g.printed.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "parent lives\n", line)
}
