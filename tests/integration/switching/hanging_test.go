//go:build integration && (darwin || linux)

package switching_test

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const needingKey = "quiver-test/needing"

func waitsAt(
	gate string,
	then string,
) string {
	return method("update", "cat "+gate+" && "+then)
}

func (s *SwitchingSuite) letOn(
	gate string,
) {
	s.Require().NoError(os.WriteFile(gate, []byte("go on"), 0o600))
}

func (s *SwitchingSuite) TestSwitch_AStepThatHangs_IsEndedByThePerson() {
	gate := filepath.Join(kit.Pipes(s.T(), "never"), "never")
	s.publishWorld(waitsAt(gate, "echo nightly > version"))
	stable, nightly := kit.NSFor(appKey, "stable"), kit.NSFor(appKey, "nightly")
	env := s.NewEnv()
	quiver, typed := env.CLIClient(s.T()), env.TypedClient(s.T())
	s.install(env, quiver, stable)
	folder := s.folderOf(env, stable)
	jobID := s.begin(quiver, stable, "nightly")
	running := kit.WaitForRuntime(s.T(), typed, stable, "the process of its step", patience, hasProcess)

	s.Require().NoError(quiver.CancelDownload(s.T().Context(), jobID))

	s.wait(quiver, jobID, "cancelled")
	s.False(env.ProcessAlive(running.ActiveRun.PID))
	s.Equal("stable\n", s.contentOf(folder, "version"))
	s.requireStates(env, map[string]domain.ArrowState{
		stable: domain.ArrowStateReady, toolOf(oldTool): domain.ArrowStateReady, toolOf(newTool): domain.ArrowStateAbsent,
	})
	s.Require().Equal(http.StatusCreated, typed.Add(nightly), "the name is free again")
}

func (s *SwitchingSuite) TestSwitch_WhatNeededItGoesMeanwhile_ItGoesToo() {
	gate := filepath.Join(kit.Pipes(s.T(), "leave"), "leave")
	s.publishWorld(waitsAt(gate, "echo nightly > version"))
	bare := string(domain.Namespace(kit.NSFor(appKey, "stable")).BareNamespace())
	s.publish(needingKey, manifestOf("needing", []string{bare}, method("install", "echo installed")))
	stable, nightly, needing := kit.NSFor(appKey, "stable"), kit.NSFor(appKey, "nightly"), kit.NSFor(needingKey, "v1.0.0")
	env := s.NewEnv()
	quiver, typed := env.CLIClient(s.T()), env.TypedClient(s.T())
	s.install(env, quiver, needing)
	jobID := s.begin(quiver, stable, "nightly")
	kit.WaitForRuntime(s.T(), typed, stable, "the process of its step", patience, hasProcess)
	s.Require().Equal(http.StatusAccepted, typed.Uninstall(needing, nil))
	env.WaitForState(s.T(), needing, domain.ArrowStateAbsent, patience)

	s.letOn(gate)

	s.wait(quiver, jobID, "done")
	s.requireStates(env, map[string]domain.ArrowState{nightly: domain.ArrowStateAbsent, toolOf(newTool): domain.ArrowStateAbsent})
}
