//go:build darwin || linux

package wizard

import (
	"bufio"
	"io"
	"os"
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

type leftover struct {
	path string
}

func newLeftover(
	t *testing.T,
) leftover {
	t.Helper()
	return leftover{path: filepath.Join(t.TempDir(), "left.pid")}
}

func (l leftover) named() string {
	return "& echo $! > '" + l.path + "'; exit 0"
}

func (l leftover) isOver(
	t *testing.T,
) <-chan struct{} {
	t.Helper()
	number, err := os.ReadFile(l.path)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(number)))
	require.NoError(t, err)
	rt, err := wizrt.New(wizrt.NewTicker)
	require.NoError(t, err)
	process, err := rt.Identify(pid)
	require.NoError(t, err)
	followed := newTestWizard(t).Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: process}})
	go collectEvents(followed)
	return followed.Done()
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
			asked, answered, left := newPipe(t), newPipe(t), newLeftover(t)

			rec := runSync(t.Context(), w, methodRequest(t, method,
				runStep("(read line < '"+asked.path+"'; echo here > '"+answered.path+"') "+left.named()), runStep("exit 0")))

			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
			isOver := left.isOver(t)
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

func TestShutdown_WhileAStepWaitsForWhatItLeft_TheStepIsCompletedAndNoneFollows(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes, patienceIs(false))
	require.NoError(t, err)
	asked, answered, left := newPipe(t), newPipe(t), newLeftover(t)
	run := w.Start(t.Context(), methodRequest(t, domain.MethodInstall,
		runStep("(read line < '"+asked.path+"'; echo here > '"+answered.path+"') "+left.named()), runStep("exit 0")))
	awaitProgram(run, 2)

	require.NoError(t, w.Shutdown(t.Context()))

	rest := collectEvents(run)
	assert.Equal(t, []int{0}, rest.Completed)
	assert.Empty(t, rest.Started)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rest.Outcome)
	isOver := left.isOver(t)
	asked.say(t)
	answered.hear(t, isOver)
}
