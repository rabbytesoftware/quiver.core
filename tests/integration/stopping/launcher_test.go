//go:build integration

package stopping_test

import (
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *StoppingSuite) launched() (*scene, int, string) {
	sc := s.installed(kit.NSFor("quiver-test/leaving-launcher", "v1"))
	gates := kit.Pipes(s.T(), "leave")
	s.Require().Equal(http.StatusAccepted, sc.client.Execute(sc.ns, "execute", map[string]string{"GATES": gates}))
	return sc, kit.WaitForLeft(s.T(), sc.client, sc.ns, "execute", patience), gates
}

func (s *StoppingSuite) TestLauncher_WhatItLeft_IsStopped() {
	sc, left, _ := s.launched()

	s.Equal([2]string{"v1", "running"}, sc.refAndState())
	s.True(sc.env.ProcessAlive(left))
	s.Equal(http.StatusAccepted, sc.client.Execute(sc.ns, "_stop", nil))

	sc.env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(sc.env.ProcessAlive(left))
}

func (s *StoppingSuite) TestLauncher_WhatItLeftEndsByItself_IsReady() {
	sc, left, gates := s.launched()
	live := sc.listen()

	s.Require().NoError(os.WriteFile(filepath.Join(gates, "leave"), nil, 0o600))

	told := sc.returned(live, domain.MethodExecute)
	s.Equal("ready", told.State)
	s.Equal("success", told.LastReturn.Outcome)
	s.False(sc.env.ProcessAlive(left))
}

func (s *StoppingSuite) TestInstallStep_WhatItLeftGoesOn_IsStillInstalling() {
	env := s.NewEnv()
	sc := &scene{s: s, env: env, client: env.TypedClient(s.T()), ns: kit.NSFor("quiver-test/leaving-launcher", "v1")}
	gates := kit.Pipes(s.T(), "installed")
	s.Require().Equal(http.StatusCreated, sc.client.Add(sc.ns))
	s.Require().Equal(http.StatusAccepted, sc.client.Install(sc.ns, map[string]string{"GATES": gates}))
	left := kit.WaitForLeft(s.T(), sc.client, sc.ns, "install", patience)
	s.Equal("installing", sc.refAndState()[1])

	s.Require().NoError(os.WriteFile(filepath.Join(gates, "installed"), nil, 0o600))

	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(left))
}

func (s *StoppingSuite) TestInstaller_OpensTheAppAndEnds_TheAppIsFoundAndStopped() {
	sc := s.installed(kit.NSFor("quiver-test/installer-opens-app", "v1"), kit.WithAppWatch(time.Hour))

	s.Require().Equal(http.StatusUnprocessableEntity, sc.client.Execute(sc.ns, "execute", nil))
	app := sc.pid()
	program, err := os.FindProcess(app)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = program.Kill() })
	s.Require().Equal(http.StatusAccepted, sc.client.Stop(sc.ns))

	sc.env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(sc.env.ProcessAlive(app))
}
