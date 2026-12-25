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
	countEnv   = "QUIVER_PROGRAM_CHILDREN"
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
	children, err := strconv.Atoi(os.Getenv(countEnv))
	if err != nil {
		os.Exit(1)
	}
	if _, err := os.Stdin.Read(make([]byte, 1)); err != nil {
		os.Exit(1)
	}
	for range children {
		startChild()
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func startChild() {
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), roleEnv+"="+roleChild)
	child.Stdout = os.Stdout
	if err := child.Start(); err != nil {
		os.Exit(1)
	}
}

func playChild() {
	_, _ = os.Stdout.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	never, keep, err := os.Pipe()
	if err != nil {
		os.Exit(1)
	}
	_, _ = never.Read(make([]byte, 1))
	_ = keep.Close()
}

func left(
	going program.Program,
) *domainRuntime.Process {
	going.Look()
	return going.Left()
}

type family struct {
	list    proclist.Proclist
	parent  domainRuntime.ProcessID
	child   domainRuntime.ProcessID
	leave   func()
	printed *bufio.Reader

	siblings []domainRuntime.ProcessID
}

func startFamily(
	t *testing.T,
) family {
	t.Helper()
	return startWith(t, 1)
}

func startSiblings(
	t *testing.T,
) family {
	t.Helper()
	return startWith(t, 2)
}

func startWith(
	t *testing.T,
	children int,
) family {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), roleEnv+"="+roleParent, countEnv+"="+strconv.Itoa(children))
	cmd.SysProcAttr = ofItsOwn()
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	cmd.Stdout = writer
	require.NoError(t, cmd.Start())
	require.NoError(t, writer.Close())

	printed := bufio.NewReader(reader)
	f := family{list: proclist.New(), printed: printed}
	f.parent, err = f.list.Identify(cmd.Process.Pid)
	require.NoError(t, err)
	hold(t, f.parent)
	_, err = io.WriteString(stdin, "start")
	require.NoError(t, err)
	for range children {
		f.siblings = append(f.siblings, f.nextPrinted(t))
	}
	f.child = f.siblings[0]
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

func startAlone(
	t *testing.T,
) (domainRuntime.ProcessID, func() error) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), roleEnv+"="+roleParent, countEnv+"=0")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	process, err := proclist.New().Identify(cmd.Process.Pid)
	require.NoError(t, err)
	return process, func() error {
		_, _ = io.WriteString(stdin, "start")
		_ = stdin.Close()
		return cmd.Wait()
	}
}

func (f family) nextPrinted(
	t *testing.T,
) domainRuntime.ProcessID {
	t.Helper()
	line, err := f.printed.ReadString('\n')
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)
	process, err := f.list.Identify(pid)
	require.NoError(t, err)
	return process
}

func endLeft(
	t *testing.T,
	f family,
) {
	t.Helper()
	for _, process := range append(f.siblings, f.parent) {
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
	require.NoError(t, f.open(f.child).AwaitEnd(t.Context(), patience))
	assert.False(t, f.list.IsRunning(f.parent))
	assert.False(t, f.list.IsRunning(f.child))
}

func (f family) open(
	process domainRuntime.ProcessID,
) program.Program {
	return program.New(f.list, nobodys{}, patiently, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: process}})
}

func (f family) openImpatient(
	process domainRuntime.ProcessID,
) program.Program {
	return program.New(f.list, nobodys{}, impatiently, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: process}})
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

type nobodys struct{}

func (nobodys) IsNamedIn(
	string,
	[]string,
) bool {
	return false
}

func (nobodys) Is(
	proclist.Entry,
	[]string,
) bool {
	return false
}

func (nobodys) Among(
	[]proclist.Entry,
	domainRuntime.Process,
) []domainRuntime.ProcessID {
	return nil
}

type standIn struct {
	nobodys
	process domainRuntime.ProcessID
}

func (s standIn) Is(
	entry proclist.Entry,
	_ []string,
) bool {
	return entry.ProcessID == s.process
}

func (s standIn) Among(
	entries []proclist.Entry,
	process domainRuntime.Process,
) []domainRuntime.ProcessID {
	if process.IsBrowser {
		return nil
	}
	var found []domainRuntime.ProcessID
	for _, entry := range entries {
		if entry.ProcessID == s.process {
			found = append(found, entry.ProcessID)
		}
	}
	return found
}

func (f family) started() domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.parent, Group: f.parent.PID}}
}

func tellNobody(
	domainRuntime.Process,
) {
}
