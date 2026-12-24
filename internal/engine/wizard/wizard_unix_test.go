//go:build darwin || linux

package wizard

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

const watchedPatience = 47 * time.Minute

func patienceIs(
	isOver bool,
) Option {
	return func(o *options) {
		o.patience = watchedPatience
		o.ticker = func(every time.Duration) (<-chan time.Time, func()) {
			if every != watchedPatience {
				return wizrt.NewTicker(every)
			}
			if !isOver {
				return nil, func() {}
			}
			expired := make(chan time.Time)
			close(expired)
			return expired, func() {}
		}
	}
}

type pipe struct {
	path string
	file *os.File
}

func newPipe(
	t *testing.T,
) pipe {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pipe")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	file, err := os.OpenFile(path, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return pipe{path: path, file: file}
}

func (p pipe) say(
	t *testing.T,
) {
	t.Helper()
	_, err := io.WriteString(p.file, "go\n")
	require.NoError(t, err)
}

func (p pipe) hear(
	t *testing.T,
) {
	t.Helper()
	_, err := bufio.NewReader(p.file).ReadString('\n')
	require.NoError(t, err)
}

func copyOf(
	t *testing.T,
	name string,
	path string,
) string {
	t.Helper()
	program, err := exec.LookPath(name)
	require.NoError(t, err)
	raw, err := os.ReadFile(program)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, raw, 0o700))
	return path
}

func methodRequest(
	t *testing.T,
	method string,
	steps ...domainstep.Step,
) RunRequest {
	req := newTestReq(steps...)
	req.ID, req.Method, req.WorkDir = "the-run", method, t.TempDir()
	return req
}

func runStep(
	command string,
) domainstep.RunStep {
	return domainstep.NewRunStep("run", command, false, "", true)
}

func TestInstall_LeavesAServiceBehind_GoesOnWithoutEndingIt(
	t *testing.T,
) {
	for _, method := range []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodUninstall, "backup"} {
		t.Run(method, func(
			t *testing.T,
		) {
			w, err := New(nil, testExtractMaxBytes, patienceIs(true))
			require.NoError(t, err)
			asked, answered := newPipe(t), newPipe(t)

			rec := runSync(t.Context(), w, methodRequest(t, method,
				runStep("(read line < '"+asked.path+"'; echo here > '"+answered.path+"') & exit 0"), runStep("exit 0")))

			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
			assert.NotEmpty(t, rec.Left)
			asked.say(t)
			answered.hear(t)
		})
	}
}

func TestUninstall_HandsOverToACopyOfItself_IsWaitedFor(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes, patienceIs(false))
	require.NoError(t, err)
	asked := newPipe(t)
	program := filepath.Join(t.TempDir(), "program")
	require.NoError(t, os.WriteFile(program, nil, 0o600))

	run := w.Start(t.Context(), methodRequest(t, domain.MethodUninstall,
		runStep("(read line < '"+asked.path+"'; rm '"+program+"') & exit 0"), runStep("test ! -e '"+program+"'")))
	pids := 0
	for ev := range run.Events() {
		ev.Answer(nil)
		if ev.Kind != EventKindPID {
			continue
		}
		if pids++; pids == 2 {
			asked.say(t)
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, run.Outcome())
}

func TestInstall_StartsTheAppItPutThere_IsNotHeldByIt(
	t *testing.T,
) {
	home := t.TempDir()
	w, err := New(nil, testExtractMaxBytes, patienceIs(false), WithSandboxHome(home))
	require.NoError(t, err)
	folder, _ := installApp(t, w, home, "github.com/acme/started@v1", "Started")
	require.NoError(t, os.Remove(filepath.Join(folder, ".quiver-app")))
	asked := newPipe(t)
	program := copyOf(t, "cat", filepath.Join(folder, "bin", "app"))
	req := methodRequest(t, domain.MethodInstall,
		runStep("'"+program+"' '"+asked.path+"' & exit 0"),
		domainstep.NewExposeStep(string(domain.ExposeKindDesktop), "App", "${WORKDIR}/bin/app"))
	req.WorkDir, req.Namespace = folder, "github.com/acme/started@v1"

	rec := runSync(t.Context(), w, req)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	require.NotEmpty(t, rec.PIDs)
	assert.NotEmpty(t, rec.Left)
	requireRunningFrom(t, w, program)
}

func requireRunningFrom(
	t *testing.T,
	w Wizard,
	program string,
) {
	t.Helper()
	program, err := filepath.EvalSymlinks(program)
	require.NoError(t, err)
	running, err := w.(*wizard).runtime.Running(t.Context())
	require.NoError(t, err)
	for _, entry := range running {
		if entry.Path == program {
			require.NoError(t, w.EndProcess(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: entry.ProcessID}}))
			return
		}
	}
	t.Fatalf("nothing runs from %s", program)
}

func TestShutdown_WhileAStepWaitsForWhatItLeft_TheStepIsCompletedAndNoneFollows(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes, patienceIs(false))
	require.NoError(t, err)
	asked, answered := newPipe(t), newPipe(t)
	run := w.Start(t.Context(), methodRequest(t, domain.MethodInstall,
		runStep("(read line < '"+asked.path+"'; echo here > '"+answered.path+"') & exit 0"), runStep("exit 0")))
	awaitProgram(run, 2)

	require.NoError(t, w.Shutdown(t.Context()))

	rest := collectEvents(run)
	assert.Equal(t, []int{0}, rest.Completed)
	assert.Empty(t, rest.Started)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rest.Outcome)
	asked.say(t)
	answered.hear(t)
}
