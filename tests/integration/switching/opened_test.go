//go:build integration && (darwin || linux)

package switching_test

import (
	"net/http"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	editorKey = "quiver-test/editor"

	editorManifest = `schema: "arrow@v0"
metadata:
  name: %NAME%
  description: An app a person can open without Quiver
targets:
  "%OS%/*":
    lifecycle:
      install:
        - type: run
          title: Install
          command: 'mkdir -p "$(dirname %PROGRAM%)" && cp "$(command -v sleep)" %PROGRAM%'
      update:
        - type: run
          title: Update
          command: '%UPDATE%'
      uninstall:
        - type: run
          title: Uninstall
          command: echo uninstalled
      execute:
        - type: run
          title: Open
          command: '%PROGRAM% 3600'
    expose:
      desktop:
        - name: Editor
          path: "${INSTALL_PATH}/%APP%"
`
)

func programOfEditor() (program, app string) {
	if goruntime.GOOS == "darwin" {
		return "Editor.app/Contents/MacOS/sleep", "Editor.app"
	}
	return "app/sleep", "app/sleep"
}

func editor(
	name string,
	update string,
) string {
	program, app := programOfEditor()
	filled := strings.NewReplacer("%OS%", goruntime.GOOS, "%NAME%", name, "%UPDATE%", update).Replace(editorManifest)
	return strings.NewReplacer("%PROGRAM%", program, "%APP%", app).Replace(filled)
}

type openedApp struct {
	env    *kit.Env
	quiver *client.Client
	stable string
	folder string
	jobID  string
	app    *exec.Cmd
}

func (s *SwitchingSuite) openedInTheSteps() *openedApp {
	gate := filepath.Join(kit.Pipes(s.T(), "leave"), "leave")
	return s.openedOver(gate, editor("nightly", "cat "+gate+" && echo nightly > version"))
}

func (s *SwitchingSuite) openedOver(
	gate string,
	nightly string,
) *openedApp {
	s.publish(editorKey, editor("stable", "echo stable"), nightly)
	o := &openedApp{env: s.NewEnv(kit.WithAppWatch(time.Hour)), stable: kit.NSFor(editorKey, "stable")}
	o.quiver = o.env.CLIClient(s.T())
	s.install(o.env, o.quiver, o.stable)
	o.folder = s.folderOf(o.env, o.stable)
	o.jobID = s.begin(o.quiver, o.stable, "nightly")
	kit.WaitForRuntime(s.T(), o.env.TypedClient(s.T()), o.stable, "the process of its step", patience, hasProcess)
	program, _ := programOfEditor()
	o.app = s.open(filepath.Join(o.folder, program))
	s.letOn(gate)
	s.waitsForTheApp(o)
	return o
}

func isRunning(
	pid int,
) func(
	runtime dto.ArrowRuntimeDTO,
) bool {
	return func(runtime dto.ArrowRuntimeDTO) bool {
		return runtime.State == string(domain.ArrowStateRunning) && hasProcess(runtime) && runtime.ActiveRun.PID == pid
	}
}

func (s *SwitchingSuite) waitsForTheApp(
	o *openedApp,
) {
	kit.WaitForRuntime(s.T(), o.env.TypedClient(s.T()), o.stable, "the app", patience, isRunning(o.app.Process.Pid))
	job := kit.WaitForJob(s.T(), o.quiver, o.jobID, isWaitingFor(o.stable))
	s.Equal("installing", job.Stage)
	s.Equal(o.folder, s.folderOf(o.env, o.stable), "nothing is moved")
}

func (s *SwitchingSuite) isSwitched(
	o *openedApp,
) {
	nightly := kit.NSFor(editorKey, "nightly")
	s.Empty(s.wait(o.quiver, o.jobID, "done").WaitingFor)
	s.Equal(o.folder, s.folderOf(o.env, nightly))
	s.Equal("nightly\n", s.contentOf(o.folder, "version"))
	after, status := o.env.TypedClient(s.T()).GetDetail(nightly)
	s.Equal(http.StatusOK, status)
	s.Equal("nightly", after.Name)
	s.Equal(string(domain.ArrowStateReady), after.State)
}

func (s *SwitchingSuite) TestSwitch_AnAppOpenedInItsSteps_IsWaitedForAndCanBeStopped() {
	o := s.openedInTheSteps()

	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Stop(o.stable))

	s.ErrorContains(o.app.Wait(), "terminated")
	s.isSwitched(o)
}

func (s *SwitchingSuite) TestSwitch_CoreEndsWhileTheAppIsOpen_GoesOnWhenItIsQuit() {
	o := s.openedInTheSteps()
	o.env.CloseWithoutKilling()
	o.env = s.NewEnvWithHome(o.env.Home, kit.WithAppWatch(time.Hour))
	o.quiver = o.env.CLIClient(s.T())
	s.waitsForTheApp(o)

	s.Require().NoError(o.app.Process.Kill())
	s.ErrorContains(o.app.Wait(), "killed")

	s.isSwitched(o)
}

func (s *SwitchingSuite) TestSwitch_CoreIsKilledBeforeTheMoves_TheAppIsStillWaitedFor() {
	home, gates := kit.ShortTempDir(s.T()), kit.Pipes(s.T(), "leave")
	first, second := kit.NSFor("quiver-test/opened-switch", "v1"), kit.NSFor("quiver-test/opened-switch", "v2")
	daemon := kit.StartKillable(s.T(), "^TestDaemon$", home)
	typed, quiver := daemon.TypedClient(s.T()), daemon.CLIClient(s.T())
	s.Require().Equal(http.StatusCreated, typed.Add(first))
	s.wait(quiver, kit.Begin(s.T(), quiver, first, "install"), "done")
	jobID, _, err := quiver.SwitchArrow(s.T().Context(), first, "v2", map[string]string{"GATES": gates})
	s.Require().NoError(err)
	kit.WaitForRuntime(s.T(), typed, first, "the process of its step", patience, hasProcess)
	program, _ := programOfEditor()
	app := s.open(s.programUnder(home, program))
	s.letOn(filepath.Join(gates, "leave"))
	kit.WaitForRuntime(s.T(), typed, first, "the app", patience, isRunning(app.Process.Pid))

	daemon.Kill()
	env := s.NewEnvWithHome(home, kit.WithAppWatch(time.Hour))

	kit.WaitForRuntime(s.T(), env.TypedClient(s.T()), first, "the app", patience, isRunning(app.Process.Pid))
	kit.WaitForJob(s.T(), env.CLIClient(s.T()), jobID, isWaitingFor(first))
	s.Require().NoError(app.Process.Kill())
	s.ErrorContains(app.Wait(), "killed")
	s.wait(env.CLIClient(s.T()), jobID, "done")
	s.Equal("2\n", s.contentOf(s.folderOf(env, second), "version"))
}

func (s *SwitchingSuite) programUnder(
	home string,
	program string,
) string {
	found, err := filepath.Glob(filepath.Join(home, "namespaces", "*", "*", "*", program))
	s.Require().NoError(err)
	s.Require().Len(found, 1)
	return found[0]
}

func (s *SwitchingSuite) open(
	program string,
) *exec.Cmd {
	app := exec.Command(program, "3600")
	s.Require().NoError(app.Start())
	s.T().Cleanup(func() { _ = app.Process.Kill() })
	return app
}

func (s *SwitchingSuite) TestSwitch_ItsStepsLeaveTheAppOpen_WaitsForItToo() {
	program, _ := programOfEditor()
	s.publish(editorKey, editor("stable", "echo stable"), editor("nightly", "echo nightly > version && { "+program+" 3600 & }"))
	o := &openedApp{env: s.NewEnv(kit.WithAppWatch(time.Hour)), stable: kit.NSFor(editorKey, "stable")}
	o.quiver = o.env.CLIClient(s.T())
	s.install(o.env, o.quiver, o.stable)
	o.folder = s.folderOf(o.env, o.stable)

	o.jobID = s.begin(o.quiver, o.stable, "nightly")

	o.env.WaitForState(s.T(), o.stable, domain.ArrowStateRunning, patience)
	running := kit.WaitForRuntime(s.T(), o.env.TypedClient(s.T()), o.stable, "the app", patience, hasProcess)
	s.T().Cleanup(func() { kit.KillGroup(running.ActiveRun.PID) })
	kit.WaitForJob(s.T(), o.quiver, o.jobID, isWaitingFor(o.stable))
	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Stop(o.stable))
	s.isSwitched(o)
	s.False(o.env.ProcessAlive(running.ActiveRun.PID))
}

func (s *SwitchingSuite) TestSwitch_WhatItAdded_StaysWhileTheAppIsOpen() {
	s.publishTools()
	s.publish(needingKey, manifestOf("needing", []string{toolOf(newTool)}, method("install", "echo installed")))
	gate := filepath.Join(kit.Pipes(s.T(), "leave"), "leave")
	needing := kit.NSFor(needingKey, "v1.0.0")
	o := s.openedOver(gate, needingTool(editor("nightly", "cat "+gate+" && echo nightly > version")))
	s.install(o.env, o.quiver, needing)

	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Uninstall(needing, nil))
	o.env.WaitForState(s.T(), needing, domain.ArrowStateAbsent, patience)

	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Stop(o.stable))
	s.ErrorContains(o.app.Wait(), "terminated")
	s.isSwitched(o)
	tool, status := o.env.TypedClient(s.T()).GetDetail(toolOf(newTool))
	s.Equal(http.StatusOK, status)
	s.Equal(string(domain.ArrowStateReady), tool.State)
}

func needingTool(
	manifest string,
) string {
	return strings.Replace(manifest, "    lifecycle:\n", toolsLine([]string{toolOf(newTool)})+"    lifecycle:\n", 1)
}
