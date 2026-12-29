package wizard

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

const (
	waiterEnv = "QUIVER_WIZARD_WAITER"
	readerEnv = "QUIVER_WIZARD_READER"
)

func TestMain(
	m *testing.M,
) {
	if os.Getenv(waiterEnv) != "" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	if os.Getenv(readerEnv) != "" {
		printAll(os.Args[1:])
		return
	}
	if address := os.Getenv(awaitsEnv); address != "" {
		awaitRelease(address)
		return
	}
	os.Exit(m.Run())
}

func printAll(
	files []string,
) {
	for _, name := range files {
		file, err := os.Open(name)
		if err != nil {
			os.Exit(1)
		}
		_, _ = io.Copy(os.Stdout, file)
		_ = file.Close()
	}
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

const awaitsEnv = "QUIVER_WIZARD_AWAITS"

type awaiting struct {
	step     domainstep.RunStep
	listener net.Listener
}

func newAwaiting(
	t *testing.T,
) awaiting {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv(awaitsEnv, listener.Addr().String())
	program, err := os.Executable()
	require.NoError(t, err)
	return awaiting{step: domainstep.NewRunStep("wait", program, false, "", true), listener: listener}
}

func (a awaiting) started(
	t *testing.T,
) net.Conn {
	t.Helper()
	conn, err := a.listener.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (a awaiting) release(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, a.started(t).Close())
}

func awaitRelease(
	address string,
) {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		os.Exit(1)
	}
	_, _ = io.Copy(io.Discard, conn)
}

type testRecord struct {
	Started        []int
	Completed      []int
	Failed         []int
	PIDs           []int
	Surfaces       []*domainRuntime.Surface
	SurfacesClosed int
	Notes          map[int]string
	Outcome        domainRuntime.ExecutionOutcome
}

func (r *testRecord) note(
	e Event,
) {
	if e.Note == "" {
		return
	}
	if r.Notes == nil {
		r.Notes = map[int]string{}
	}
	r.Notes[e.StepIndex] = e.Note
}

func collectEvents(
	exec Execution,
) testRecord {
	var rec testRecord
	for e := range exec.Events() {
		e.Answer(nil)
		switch e.Kind {
		case EventKindStepStarted:
			rec.Started = append(rec.Started, e.StepIndex)
		case EventKindStepCompleted:
			rec.Completed = append(rec.Completed, e.StepIndex)
			rec.note(e)
		case EventKindStepFailed:
			rec.Failed = append(rec.Failed, e.StepIndex)
		case EventKindPID:
			rec.PIDs = append(rec.PIDs, e.Process.PID)
		case EventKindSurface:
			rec.Surfaces = append(rec.Surfaces, e.Surface)
		case EventKindSurfaceClosed:
			rec.SurfacesClosed++
		case EventKindUnended, EventKindEnded:
		}
	}
	rec.Outcome = exec.Outcome()
	return rec
}

func runSync(
	ctx context.Context,
	w Wizard,
	req RunRequest,
) testRecord {
	return collectEvents(w.Start(ctx, req))
}

const testExtractMaxBytes = int64(1 << 20)

func newTestWizard(
	t *testing.T,
) Wizard {
	t.Helper()
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)
	return w
}

func newTestReq(
	steps ...domainstep.Step,
) RunRequest {
	return RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    "_install",
		Variables: map[string]string{},
		Steps:     steps,
		WorkDir:   os.TempDir(),
	}
}

func stopRequest(
	stops RunRequest,
) RunRequest {
	req := newTestReq(domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "", true))
	req.ID, req.Method, req.Stops = "the-stop", domain.MethodStop, stops.ID
	return req
}

func waitingRequest() RunRequest {
	command := "sleep 300"
	if goruntime.GOOS == "windows" {
		command = "ping -n 300 127.0.0.1"
	}
	req := newTestReq(domainstep.NewRunStep("wait", command, false, "", true))
	req.ID, req.Method = "the-run", domain.MethodExecute
	return req
}

func awaitProgram(
	run Execution,
	told int,
) domainRuntime.Process {
	for ev := range run.Events() {
		ev.Answer(nil)
		if ev.Kind != EventKindPID {
			continue
		}
		if told--; told == 0 {
			return ev.Process
		}
	}
	return domainRuntime.Process{}
}

func isRunning(
	w Wizard,
	process domainRuntime.ProcessID,
) bool {
	return w.Living(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: process}}) != nil
}
