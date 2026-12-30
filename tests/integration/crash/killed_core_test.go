//go:build integration && !windows

package crash_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
	"github.com/rabbytesoftware/quiver.core/tests/liveness"
)

const killedNS = "github.com/quiver-test/self-update-fixture@v1"

type killableCore struct {
	*client.Client
	binary string
	home   string
	daemon *exec.Cmd
	events <-chan dto.ArrowRuntimeDTO
}

func newKillableCore(
	t *testing.T,
) *killableCore {
	t.Helper()
	home, err := os.MkdirTemp("", "qk")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(home) })

	binary := filepath.Join(t.TempDir(), "quiver")
	build := exec.Command("go", "build", "-o", binary, "./cmd/quiver")
	build.Dir = "../../.."
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))

	c, err := client.New("unix://" + filepath.Join(home, "quiver.sock"))
	require.NoError(t, err)
	return &killableCore{Client: c, binary: binary, home: home}
}

func (c *killableCore) boot(
	t *testing.T,
) {
	t.Helper()
	said, says, err := os.Pipe()
	require.NoError(t, err)
	c.daemon = exec.Command(c.binary, "daemon")
	c.daemon.Env = append(os.Environ(), "QUIVER_HOME="+c.home, "HOME="+c.home, "HTTPS_PROXY=http://127.0.0.1:1")
	c.daemon.Stdout, c.daemon.Stderr = says, says
	require.NoError(t, c.daemon.Start())
	require.NoError(t, says.Close())
	t.Cleanup(func() { _ = c.daemon.Process.Kill() })

	output := bufio.NewScanner(said)
	for output.Scan() && !strings.Contains(output.Text(), "starting quiver daemon") {
	}
	require.NoError(t, output.Err())
	go func() { _, _ = io.Copy(io.Discard, said) }()

	c.awaitReady(t)
	c.events, err = c.SubscribeRuntime(context.Background(), killedNS)
	require.NoError(t, err)
}

func (c *killableCore) awaitReady(
	t *testing.T,
) {
	t.Helper()
	err := c.Health(t.Context())
	for client.IsStarting(err) {
		err = c.Health(t.Context())
	}
	require.NoError(t, err)
}

func (c *killableCore) kill(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, c.daemon.Process.Kill())
	require.Error(t, c.daemon.Wait())
}

func (c *killableCore) waitFor(
	t *testing.T,
	isIt func(rt dto.ArrowRuntimeDTO) bool,
) dto.ArrowRuntimeDTO {
	t.Helper()
	for rt := range c.events {
		if isIt(rt) {
			return rt
		}
	}
	require.FailNow(t, "Core went down before it said so")
	return dto.ArrowRuntimeDTO{}
}

func (c *killableCore) begin(
	t *testing.T,
	method string,
) {
	t.Helper()
	_, err := c.ExecuteMethod(context.Background(), killedNS, method, nil)
	require.NoError(t, err)
}

const printingArrow = `schema: "arrow@v0"
metadata:
  name: quiver-test.printing
  description: Prints before and after Core is killed
targets:
  "*":
    lifecycle:
      execute:
        - type: run
          command: "exec 3> %[1]s/said; echo begun; read go < %[1]s/go; echo one; echo two >&2; echo three; echo alive >&3; sleep 300"
          title: Execute
          timeout: 310s
          exit_on_failure: true
      stop:
        - type: signal
          signal: graceful
          title: Stop
          timeout: 5s
          exit_on_failure: false
`

func openToSay(
	t *testing.T,
	path string,
) *os.File {
	t.Helper()
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	pipe, err := os.OpenFile(path, os.O_RDWR, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pipe.Close() })
	return pipe
}

func openToHear(
	t *testing.T,
	path string,
) *os.File {
	t.Helper()
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	pipe, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	require.NoError(t, err)
	require.NoError(t, syscall.SetNonblock(pipe, false))
	heard := os.NewFile(uintptr(pipe), path)
	t.Cleanup(func() { _ = heard.Close() })
	return heard
}

func (c *killableCore) waitPrinted(
	t *testing.T,
	want string,
) {
	t.Helper()
	conn, err := kit.NewClient(t, "http://localhost", filepath.Join(c.home, "quiver.sock")).FollowOutput(killedNS, "?since=0")
	require.NoError(t, err)
	defer conn.Close()
	var event output.EventDTO
	for event.Text == "" {
		require.NoError(t, conn.ReadJSON(&event))
		require.NotEqual(t, output.EventEnded, event.Event, "the program ended before it printed")
	}
	require.Equal(t, want, event.Text)
}

func isReady(
	rt dto.ArrowRuntimeDTO,
) bool {
	return rt.State == string(domain.ArrowStateReady)
}

func hasProgram(
	rt dto.ArrowRuntimeDTO,
) bool {
	return rt.State == string(domain.ArrowStateRunning) && rt.ActiveRun != nil && rt.ActiveRun.PID > 0
}

func TestKilledCore_ItsArrowRunsOnAndCanBeStopped(
	t *testing.T,
) {
	ctx := context.Background()
	core := newKillableCore(t)
	core.boot(t)
	manifest := kit.ReadFixture(t, "self-update-fixture/arrow.yaml")
	require.NoError(t, core.SeedArrowManifest(ctx, killedNS, manifest))
	core.begin(t, "install")
	core.waitFor(t, isReady)
	core.begin(t, "execute")
	pid := core.waitFor(t, hasProgram).ActiveRun.PID
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })

	core.kill(t)
	core.boot(t)

	resumed, err := core.GetRuntime(ctx, killedNS)
	require.NoError(t, err)
	assert.Equal(t, string(domain.ArrowStateRunning), resumed.State)
	require.NotNil(t, resumed.ActiveRun)
	assert.Equal(t, pid, resumed.ActiveRun.PID)

	core.begin(t, "stop")
	stopped := core.waitFor(t, isReady)
	require.NotNil(t, stopped.LastReturn)
	assert.Equal(t, domain.MethodStop, stopped.LastReturn.Method)
	assert.Equal(t, "success", stopped.LastReturn.Outcome)
	assert.False(t, liveness.IsAlive(t, pid))

	_, err = core.Shutdown(ctx)
	require.NoError(t, err)
	require.NoError(t, core.daemon.Wait())
}

func TestKilledCore_AProgramThatPrintsRunsOn(
	t *testing.T,
) {
	ctx := context.Background()
	core := newKillableCore(t)
	core.boot(t)
	pipes := t.TempDir()
	letGo, said := openToSay(t, filepath.Join(pipes, "go")), openToHear(t, filepath.Join(pipes, "said"))
	require.NoError(t, core.SeedArrowManifest(ctx, killedNS, fmt.Appendf(nil, printingArrow, pipes)))
	core.begin(t, "install")
	core.waitFor(t, isReady)
	core.begin(t, "execute")
	pid := core.waitFor(t, hasProgram).ActiveRun.PID
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })

	core.waitPrinted(t, "begun\n")
	begun := printedBy(t, core)
	core.kill(t)
	_, err := letGo.WriteString("go\n")
	require.NoError(t, err)

	word := make([]byte, len("alive\n"))
	_, err = io.ReadFull(said, word)
	require.NoError(t, err, "the program ended when it printed")
	assert.Equal(t, "alive\n", string(word))

	core.boot(t)
	after := printedBy(t, core)
	require.NotEmpty(t, begun.ExecutionID)
	assert.Equal(t, output.DTO{Method: "execute", ExecutionID: begun.ExecutionID, Text: "begun\none\ntwo\nthree\n", Next: 20, Running: true}, after)
}

func printedBy(
	t *testing.T,
	core *killableCore,
) output.DTO {
	t.Helper()
	resp := kit.NewClient(t, "http://localhost", filepath.Join(core.home, "quiver.sock")).ReadOutput(killedNS, "")
	defer resp.Body.Close()
	var answer struct {
		Data output.DTO `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&answer))
	return answer.Data
}

func TestKilledCore_DuringAnInstall_TheNextOneEndsItsProgram(
	t *testing.T,
) {
	ctx := context.Background()
	held := kit.NewHeldStep(t)
	core := newKillableCore(t)
	core.boot(t)
	require.NoError(t, core.SeedArrowManifest(ctx, killedNS, held.In(kit.ReadFixture(t, "tool-a-slow/arrow.yaml"))))
	core.begin(t, "install")
	installing := core.waitFor(t, func(rt dto.ArrowRuntimeDTO) bool { return rt.ActiveRun != nil && rt.ActiveRun.PID > 0 })
	pid := installing.ActiveRun.PID
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
	held.WaitBegun(t)

	core.kill(t)
	require.True(t, liveness.IsAlive(t, pid), "the installer outlives a killed Core")
	core.boot(t)

	assert.False(t, liveness.IsAlive(t, pid))
	recovered, err := core.GetRuntime(ctx, killedNS)
	require.NoError(t, err)
	assert.Equal(t, string(domain.ArrowStateAbsent), recovered.State)
	_, err = core.Shutdown(ctx)
	require.NoError(t, err)
	require.NoError(t, core.daemon.Wait())
}
