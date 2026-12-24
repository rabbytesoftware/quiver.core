package program_test

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const (
	roleEnv    = "QUIVER_PROGRAM_ROLE"
	roleParent = "parent"
	roleChild  = "child"
	patience   = time.Minute
)

func TestMain(
	m *testing.M,
) {
	switch os.Getenv(roleEnv) {
	case roleParent:
		playParent()
	case roleChild:
		playChild()
	default:
		os.Exit(m.Run())
	}
}

func playParent() {
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), roleEnv+"="+roleChild)
	child.Stdout = os.Stdout
	if err := child.Start(); err != nil {
		os.Exit(1)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func playChild() {
	_, _ = os.Stdout.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	select {}
}

type family struct {
	list    proclist.Proclist
	parent  domainRuntime.ProcessID
	child   domainRuntime.ProcessID
	leave   func()
	printed *bufio.Reader
}

func startFamily(
	t *testing.T,
) family {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), roleEnv+"="+roleParent)
	cmd.SysProcAttr = ofItsOwn()
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	cmd.Stdout = writer
	require.NoError(t, cmd.Start())
	require.NoError(t, writer.Close())

	printed := bufio.NewReader(reader)
	line, err := printed.ReadString('\n')
	require.NoError(t, err)
	child, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)

	f := family{list: proclist.New(), printed: printed}
	f.parent, err = f.list.Identify(cmd.Process.Pid)
	require.NoError(t, err)
	f.child, err = f.list.Identify(child)
	require.NoError(t, err)
	gone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(gone)
	}()
	f.leave = func() {
		_ = stdin.Close()
		<-gone
	}
	t.Cleanup(func() {
		endLeft(t, f)
		f.leave()
		_ = reader.Close()
	})
	return f
}

func endLeft(
	t *testing.T,
	f family,
) {
	t.Helper()
	for _, process := range []domainRuntime.ProcessID{f.parent, f.child} {
		found, err := os.FindProcess(process.PID)
		if err != nil || !f.list.IsRunning(process) {
			continue
		}
		assert.NoError(t, found.Kill())
	}
}

func (f family) requireAllGone(
	t *testing.T,
) {
	t.Helper()
	_, err := io.Copy(io.Discard, f.printed)
	require.NoError(t, err)
	require.NoError(t, f.open(f.parent).AwaitEnd(t.Context(), patience))
	assert.False(t, f.list.IsRunning(f.parent))
	assert.False(t, f.list.IsRunning(f.child))
}

func (f family) open(
	process domainRuntime.ProcessID,
) program.Program {
	return program.New(f.list, patiently, domainRuntime.Process{ProcessID: process})
}

func (f family) openImpatient(
	process domainRuntime.ProcessID,
) program.Program {
	return program.New(f.list, impatiently, domainRuntime.Process{ProcessID: process})
}

func patiently(
	every time.Duration,
) (<-chan time.Time, func()) {
	if every == patience {
		return nil, func() {}
	}
	return ticked(), func() {}
}

func impatiently(
	every time.Duration,
) (<-chan time.Time, func()) {
	if every == patience {
		return ticked(), func() {}
	}
	return nil, func() {}
}

func ticked() <-chan time.Time {
	ticks := make(chan time.Time)
	close(ticks)
	return ticks
}
