package wizard

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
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
	os.Exit(m.Run())
}

type waiter struct {
	pid       int
	startedAt time.Time
	quit      func()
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
	return waiter{pid: cmd.Process.Pid, startedAt: rt.StartedAt(cmd.Process.Pid), quit: quit}
}

type pushedTicker struct {
	ticks   chan time.Time
	stopped chan struct{}
}

func newPushedTicker() pushedTicker {
	return pushedTicker{ticks: make(chan time.Time), stopped: make(chan struct{})}
}

func (p pushedTicker) tick(
	_ time.Duration,
) (<-chan time.Time, func()) {
	return p.ticks, func() { close(p.stopped) }
}

func TestWizard_Attach_ProcessEnds_OutcomeIsUnknown(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, WithTicker(ticker.tick))
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	require.True(t, w.IsSameProcess(child.pid, child.startedAt))

	attached := w.Attach(t.Context(), child.pid, child.startedAt)
	ticker.ticks <- time.Time{}
	child.quit()
	ticker.ticks <- time.Time{}

	<-attached.Done()
	assert.Equal(t, testRecord{Outcome: domainRuntime.ExecutionOutcomeUnknown}, collectEvents(attached))
	assert.False(t, w.IsSameProcess(child.pid, child.startedAt))
}

func TestWizard_Attach_AnotherProcessHasTheNumber_EndsAtOnce(
	t *testing.T,
) {
	w := newTestWizard(t)
	child := startWaiter(t, os.Args[0])

	attached := w.Attach(t.Context(), child.pid, child.startedAt.Add(-time.Hour))

	<-attached.Done()
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, attached.Outcome())
	assert.True(t, w.IsSameProcess(child.pid, child.startedAt))
}

func TestWizard_Shutdown_StopsFollowingWithoutSayingItEnded(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, WithTicker(ticker.tick))
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	attached := w.Attach(t.Context(), child.pid, child.startedAt)
	ticker.ticks <- time.Time{}

	require.NoError(t, w.Shutdown(t.Context()))

	<-ticker.stopped
	<-attached.Done()
	_, more := <-attached.Events()
	assert.False(t, more)
	assert.Empty(t, attached.Outcome())
	late := w.Attach(t.Context(), child.pid, child.startedAt)
	<-late.Done()
	assert.Empty(t, late.Outcome())
	assert.True(t, w.IsSameProcess(child.pid, child.startedAt))
}

func TestWizard_EndProcess_EndsIt(
	t *testing.T,
) {
	w := newTestWizard(t)
	command := "sleep 300"
	if goruntime.GOOS == "windows" {
		command = "ping -n 300 127.0.0.1"
	}
	req := newTestReq(domainstep.NewRunStep("wait", command, false, "", true))
	req.Method = domain.MethodExecute
	run := w.Start(t.Context(), req)

	for ev := range run.Events() {
		endOnPID(t, w, ev)
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, run.Outcome())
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
	assert.True(t, w.IsSameProcess(ev.PID, ev.StartedAt))
	require.NoError(t, w.EndProcess(context.Background(), ev.PID))
}

func TestWizard_Shutdown_CancelsARunBesideAnArrow(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(domainstep.NewRunStep("wait", "sleep 300", false, "", true))
	req.Method = "backup"
	req.Beside = true
	run := w.Start(t.Context(), req)

	for ev := range run.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, run.Outcome())
}

func TestWizard_Start_EveryRunStepPrintsToTheFile(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	req := newTestReq(
		domainstep.NewRunStep("one", "echo one", false, "5s", true),
		domainstep.NewRunStep("two", "echo two", false, "5s", true),
	)
	req.Output = file

	rec := runSync(t.Context(), newTestWizard(t), req)

	require.NoError(t, file.Close())
	require.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Regexp(t, `^one\r?\ntwo\r?\n$`, string(printed))
}

func TestWizard_Detect_FindsTheAppQuiverPlaced(
	t *testing.T,
) {
	home := t.TempDir()
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
	require.NoError(t, err)
	const opened, closed domain.Namespace = "github.com/acme/opened@v1", "github.com/acme/closed@v1"
	openedDir, openedProgram := installApp(t, w, home, opened, "Opened")
	closedDir, _ := installApp(t, w, home, closed, "Closed")
	child := startWaiter(t, openedProgram)
	desktop := []domain.ExposeEntry{{Name: "App", Path: "auto"}}

	found, err := w.Detect(t.Context(), []DetectRequest{
		{Namespace: closed, WorkDir: closedDir, Desktop: desktop},
		{Namespace: opened, WorkDir: openedDir, Desktop: desktop},
	})

	require.NoError(t, err)
	assert.Equal(t, []Detection{{Namespace: opened, PID: child.pid, StartedAt: child.startedAt}}, found)

	child.quit()
	found, err = w.Detect(t.Context(), []DetectRequest{{Namespace: opened, WorkDir: openedDir, Desktop: desktop}})
	require.NoError(t, err)
	assert.Empty(t, found)

	found, err = w.Detect(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, found)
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
