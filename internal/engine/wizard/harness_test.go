package wizard

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

const waiterEnv = "QUIVER_WIZARD_WAITER"

func TestMain(
	m *testing.M,
) {
	if os.Getenv(waiterEnv) != "" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	if address := os.Getenv(awaitsEnv); address != "" {
		awaitRelease(address)
		return
	}
	os.Exit(m.Run())
}

type waiter struct {
	process domainRuntime.ProcessID
	quit    func()
}

func startWaiter(
	t *testing.T,
	program string,
) waiter {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), program)
	cmd.Env = append(os.Environ(), waiterEnv+"=1")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	quit := func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}
	t.Cleanup(quit)

	rt, err := wizrt.New(wizrt.NewTicker)
	require.NoError(t, err)
	running, err := rt.Running(t.Context())
	require.NoError(t, err)
	at := slices.IndexFunc(running, func(
		entry wizrt.Entry,
	) bool {
		return entry.PID == cmd.Process.Pid
	})
	require.GreaterOrEqual(t, at, 0)
	return waiter{process: running[at].ProcessID, quit: quit}
}

type pushedTicker struct {
	ticks   chan time.Time
	stopped chan struct{}
}

func newPushedTicker() pushedTicker {
	return pushedTicker{ticks: make(chan time.Time), stopped: make(chan struct{})}
}

func (p pushedTicker) set(
	o *options,
) {
	o.ticker = p.tick
}

func (p pushedTicker) tick(
	_ time.Duration,
) (<-chan time.Time, func()) {
	return p.ticks, func() { close(p.stopped) }
}

func endOnPID(
	t *testing.T,
	w Wizard,
	ev Event,
) {
	t.Helper()
	if ev.Kind != EventKindPID {
		return
	}
	assert.True(t, w.IsSameProcess(ev.Process.ProcessID))
	require.NoError(t, w.EndProcess(context.Background(), ev.Process))
}

func installApp(
	t *testing.T,
	w Wizard,
	home string,
	ns domain.Namespace,
	name string,
) (string, string) {
	t.Helper()
	namespaces, err := paths.NamespacesAt(home)
	require.NoError(t, err)
	dir := filepath.Join(namespaces, filepath.FromSlash(ns.String()))
	inFolder := map[string]string{
		"darwin":  filepath.Join(name+".app", "Contents", "MacOS", name),
		"linux":   name,
		"windows": name + ".exe",
	}[goruntime.GOOS]
	program := filepath.Join(dir, inFolder)
	raw, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(program), 0o700))
	require.NoError(t, os.WriteFile(program, raw, 0o700))

	entry := filepath.ToSlash(inFolder)
	if goruntime.GOOS == "darwin" {
		entry = name + ".app"
	}
	expose := domain.Expose{Desktop: []domain.ExposeEntry{{Name: name, Path: "${WORKDIR}/" + entry}}}
	placed, err := w.(*wizard).shelf.Apply(t.Context(), ns, dir, expose, domain.ArrowMedia{})
	require.NoError(t, err)
	require.Len(t, placed.Entries, 1)
	if goruntime.GOOS == "darwin" {
		program = filepath.Join(placed.Entries[0].Location, "Contents", "MacOS", name)
	}
	return dir, program
}
