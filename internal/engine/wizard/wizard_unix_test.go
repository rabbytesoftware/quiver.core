//go:build darwin || linux

package wizard

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
		o.ticker = tickerWithPatience(isOver)
	}
}

func tickerWithPatience(
	isOver bool,
) wizrt.Ticker {
	stop := func() {}
	return func(
		every time.Duration,
	) (<-chan time.Time, func()) {
		if every != watchedPatience {
			return wizrt.NewTicker(every)
		}
		if !isOver {
			return nil, stop
		}
		expired := make(chan time.Time)
		close(expired)
		return expired, stop
	}
}

const nobodySpeaks = "nobody speaks any more\n"

type pipe struct {
	path string
	file *os.File
}

func newFifo(
	t *testing.T,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pipe")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	return path
}

func newPipe(
	t *testing.T,
) pipe {
	t.Helper()
	path := newFifo(t)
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
	isOver <-chan struct{},
) {
	t.Helper()
	go func() {
		<-isOver
		_, _ = io.WriteString(p.file, nobodySpeaks)
	}()
	line, err := bufio.NewReader(p.file).ReadString('\n')
	require.NoError(t, err)
	require.NotEqual(t, nobodySpeaks, line)
}

func endOf(
	t *testing.T,
	left []domainRuntime.ProcessID,
) <-chan struct{} {
	t.Helper()
	require.NotEmpty(t, left)
	followed := newTestWizard(t).Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: left[0]}})
	go collectEvents(followed)
	return followed.Done()
}

func readerAt(
	t *testing.T,
	path string,
) string {
	t.Helper()
	t.Setenv(readerEnv, "1")
	raw, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, raw, 0o700))
	return path
}

func greetingIn(
	t *testing.T,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "greeting")
	require.NoError(t, os.WriteFile(path, []byte("it runs\n"), 0o600))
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
			isOver := endOf(t, rec.Left)
			asked.say(t)
			answered.hear(t, isOver)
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
	asked, running := newPipe(t), newPipe(t)
	program := readerAt(t, filepath.Join(folder, "bin", "app"))
	req := methodRequest(t, domain.MethodInstall,
		runStep("'"+program+"' '"+greetingIn(t)+"' '"+asked.path+"' > '"+running.path+"' & exit 0"),
		domainstep.NewExposeStep(string(domain.ExposeKindDesktop), "App", "${WORKDIR}/bin/app"))
	req.WorkDir, req.Namespace = folder, "github.com/acme/started@v1"

	rec := runSync(t.Context(), w, req)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	require.NotEmpty(t, rec.PIDs)
	running.hear(t, endOf(t, rec.Left))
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
	isOver := endOf(t, rest.Left)
	asked.say(t)
	answered.hear(t, isOver)
}

func TestWizard_Successor_WhoTheLauncherLeftIsFoundInItsGroup(
	t *testing.T,
) {
	asked, folder := newPipe(t), t.TempDir()
	tests := map[string]struct {
		works string
		own   []string
		want  bool
	}{
		"it works in the arrow's folder": {folder, []string{folder}, true},
		"nobody can tell whose it is":    {"/", []string{folder}, false},
		"nothing is the arrow's":         {folder, nil, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			own, err := resolvedAll(tc.own)
			require.NoError(t, err)
			launcher, left := launchedFrom(t, tc.works, "cat '"+asked.path+"' > /dev/null & echo $!")
			launcher.Own = own

			next, isThere := newTestWizard(t).Successor(t.Context(), launcher)

			assert.Equal(t, tc.want, isThere)
			assert.Equal(t, tc.want, next.PID == left && next.First == launcher.ProcessID && next.Group == launcher.Group)
		})
	}
}

func TestWizard_Successor_ItIsTheNumberOfTheGroupThatCounts(
	t *testing.T,
) {
	asked := newPipe(t)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	rt, err := wizrt.New(wizrt.NewTicker)
	require.NoError(t, err)
	itself, err := rt.Identify(os.Getpid())
	require.NoError(t, err)
	launcher, left := launchedFrom(t, folder, "cat '"+asked.path+"' > /dev/null & echo $!")
	stranger := livingIn(t, folder)
	gone := domainRuntime.ProcessID{PID: 1 << 30, Birth: itself.Birth}
	tests := map[string]struct {
		family domainRuntime.Family
		want   int
	}{
		"a stranger leads a group with that number": {domainRuntime.Family{ProcessID: gone, First: gone, Group: stranger}, 0},
		"only a member's number was given anew": {
			domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: itself.PID, Birth: "another"}, First: launcher.ProcessID, Group: launcher.Group}, left,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			tc.family.Own = []string{folder}

			next, isThere := newTestWizard(t).Successor(t.Context(), domainRuntime.Process{Family: tc.family})

			assert.Equal(t, tc.want > 0, isThere)
			assert.Equal(t, tc.want, next.PID)
		})
	}
}

func livingIn(
	t *testing.T,
	folder string,
) (pid int) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "read go")
	cmd.Dir, cmd.SysProcAttr = folder, &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = errors.Join(stdin.Close(), cmd.Wait()) })
	return cmd.Process.Pid
}

func resolvedAll(
	folders []string,
) ([]string, error) {
	found := make([]string, 0, len(folders))
	var failed []error
	for _, folder := range folders {
		resolved, err := filepath.EvalSymlinks(folder)
		found, failed = append(found, resolved), append(failed, err)
	}
	return found, errors.Join(failed...)
}

func launchedFrom(
	t *testing.T,
	folder string,
	line string,
) (launcher domainRuntime.Process, left int) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "read go; "+line)
	cmd.Dir, cmd.SysProcAttr = folder, &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	group := cmd.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
	rt, err := wizrt.New(wizrt.NewTicker)
	require.NoError(t, err)
	found, err := rt.Identify(group)
	require.NoError(t, err)

	_, err = io.WriteString(stdin, "go\n")
	require.NoError(t, err)
	printed, err := bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)
	require.NoError(t, cmd.Wait())
	left, err = strconv.Atoi(strings.TrimSpace(printed))
	require.NoError(t, err)
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: found, Group: group}}, left
}
