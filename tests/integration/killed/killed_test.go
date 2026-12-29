//go:build integration

package killed_test

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const patience = 20 * time.Second

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

type DaemonSuite struct{ kit.IntegrationSuite }

func TestDaemon(
	t *testing.T,
) {
	suite.Run(t, new(DaemonSuite))
}

func (s *DaemonSuite) TestServes() {
	kit.ServeKillable(&s.IntegrationSuite)
}

type KilledSuite struct{ kit.IntegrationSuite }

func TestKilledIntegration(
	t *testing.T,
) {
	suite.Run(t, new(KilledSuite))
}

type scene struct {
	s      *KilledSuite
	home   string
	ns     string
	daemon *kit.Killable
	client *kit.TypedClient
	gates  string
	said   *kit.Voice
}

func (s *KilledSuite) scene(
	fixture string,
) *scene {
	home, gates := kit.ShortTempDir(s.T()), kit.Pipes(s.T(), "said", "leave")
	daemon := kit.StartKillable(s.T(), "^TestDaemon$", home)
	sc := &scene{s: s, home: home, ns: kit.NSFor("quiver-test/"+fixture, "v1"), daemon: daemon, client: daemon.TypedClient(s.T()), gates: gates, said: kit.Listen(s.T(), gates, "said")}
	s.Require().Equal(http.StatusCreated, sc.client.Add(sc.ns))
	s.Require().Equal(http.StatusAccepted, sc.client.Install(sc.ns, map[string]string{"GATES": gates}))
	return sc
}

func (sc *scene) installed() *scene {
	sc.daemon.WaitForState(sc.s.T(), sc.ns, domain.ArrowStateReady, patience)
	return sc
}

func (sc *scene) starts(
	method string,
) int {
	sc.s.Require().Equal(http.StatusAccepted, sc.client.Execute(sc.ns, method, nil))
	return sc.pidOf(method)
}

func (sc *scene) pidOf(
	method string,
) int {
	pid := sc.processOf(sc.client, method)
	sc.said.Said(sc.s.T(), sc.client, sc.ns, patience)
	return pid
}

func (sc *scene) stopStepAfter(
	arrow int,
) int {
	t := sc.s.T()
	sc.s.Require().Equal(http.StatusAccepted, sc.client.Stop(sc.ns))
	rt := kit.WaitForRuntime(t, sc.client, sc.ns, "the process of the stop step", patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		pid := pidIn(rt, "stop")
		return pid > 0 && pid != arrow
	})
	pid := pidIn(rt, "stop")
	t.Cleanup(func() { kit.KillGroup(pid) })
	sc.said.Said(t, sc.client, sc.ns, patience)
	return pid
}

func (sc *scene) processOf(
	client *kit.TypedClient,
	method string,
) int {
	t := sc.s.T()
	rt := kit.WaitForRuntime(t, client, sc.ns, "the process of "+method, patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return pidIn(rt, method) > 0
	})
	pid := pidIn(rt, method)
	t.Cleanup(func() { kit.KillGroup(pid) })
	return pid
}

func pidIn(
	rt dto.ArrowRuntimeDTO,
	method string,
) int {
	for _, run := range []*dto.RunRecordDTO{rt.ActiveRun, rt.SideRun} {
		if run != nil && lifecycle.MatchesMethod(run.Method, method) {
			return run.PID
		}
	}
	return 0
}

func (sc *scene) killed(
	opts ...kit.EnvOption,
) (*kit.Env, *kit.TypedClient) {
	sc.daemon.Kill()
	env := sc.s.NewEnvWithHome(sc.home, opts...)
	return env, env.TypedClient(sc.s.T())
}

func (s *KilledSuite) TestRunning_IsTakenBack_AndStopReachesIt() {
	sc := s.scene("service-running").installed()
	pid := sc.starts("start")

	env, client := sc.killed()

	s.Equal(pid, sc.processOf(client, "start"))
	s.Equal(http.StatusUnprocessableEntity, client.Execute(sc.ns, "start", nil))
	s.True(env.ProcessAlive(pid))

	s.Equal(http.StatusAccepted, client.Stop(sc.ns))
	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(pid))
}

func (s *KilledSuite) TestRunning_TheLauncherEndsWhileCoreIsDown_WhatItLeftGoesOnUnknown() {
	collect := kit.CollectOrphans(s.T())
	sc := s.scene("held-launcher").installed()
	gates := kit.Pipes(s.T(), "leave", "launcher", "go", "said")
	said := kit.Listen(s.T(), gates, "said")
	launcher, err := os.OpenFile(filepath.Join(gates, "launcher"), os.O_RDWR, 0)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusAccepted, sc.client.Execute(sc.ns, "execute", map[string]string{"GATES": gates}))
	first := sc.processOf(sc.client, "execute")
	left := kit.SaidAsLeft(s.T(), sc.client, sc.ns, said, patience)
	itsEnd, err := os.Open(filepath.Join(gates, "launcher"))
	s.Require().NoError(err)
	s.Require().NoError(launcher.Close())
	sc.daemon.Kill()
	s.Require().NoError(os.WriteFile(filepath.Join(gates, "go"), []byte("go\n"), 0o600))
	_, err = io.Copy(io.Discard, itsEnd)
	s.Require().NoError(errors.Join(err, itsEnd.Close()))
	collect(first)

	env, _ := sc.killed()

	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(first))
	s.True(env.ProcessAlive(left))
}

func (s *KilledSuite) TestRunning_TheLauncherHasEnded_WhatItLeftIsTakenBack() {
	sc := s.scene("leaving-launcher")
	kit.SaidAsLeft(s.T(), sc.client, sc.ns, sc.said, patience)
	sc.installed()
	gates := kit.Pipes(s.T(), "leave", "said")
	said := kit.Listen(s.T(), gates, "said")
	s.Require().Equal(http.StatusAccepted, sc.client.Execute(sc.ns, "execute", map[string]string{"GATES": gates}))
	left := kit.WaitForLeft(s.T(), sc.client, sc.ns, said, patience)

	env, client := sc.killed()

	s.Equal(left, sc.processOf(client, "execute"))
	s.Equal(http.StatusAccepted, client.Stop(sc.ns))
	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(left))
}

func (s *KilledSuite) TestRunning_ProcessIsGone_StartMakesOneCopy() {
	sc := s.scene("killed-service").installed()
	pid := sc.starts("execute")
	sc.daemon.Kill()
	kit.KillGroup(pid)

	env, client := sc.killed()

	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.Equal(http.StatusAccepted, client.Execute(sc.ns, "execute", nil))
	again := sc.processOf(client, "execute")
	s.NotEqual(pid, again)
	s.False(env.ProcessAlive(pid))
	s.True(env.ProcessAlive(again))
}

func (s *KilledSuite) TestRunningWithAWindow_IsEnded() {
	sc := s.scene("killed-window").installed()
	pid := sc.starts("execute")

	env, _ := sc.killed()

	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(pid))
}

func (s *KilledSuite) TestRunningWithAWindow_IgnoresTheQuestion_CoreServesAndTheRowIsHeld() {
	sc := s.scene("stubborn-window").installed()
	pid := sc.starts("execute")

	env, client := sc.killed()

	s.Equal(pid, sc.processOf(client, "execute"))
	s.Equal(http.StatusUnprocessableEntity, client.Execute(sc.ns, "execute", nil))
	s.True(env.ProcessAlive(pid))

	kit.KillGroup(pid)
	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
}

func (s *KilledSuite) TestStopping_IsTakenBack_AndTheStopStepIsLeftAlone() {
	sc := s.scene("killed-service").installed()
	pid := sc.starts("execute")
	stop := sc.stopStepAfter(pid)

	env, client := sc.killed()

	s.Equal(pid, sc.processOf(client, "execute"))
	env.WaitForState(s.T(), sc.ns, domain.ArrowStateRunning, patience)
	s.True(env.ProcessAlive(pid))
	s.True(env.ProcessAlive(stop))
}

func (s *KilledSuite) TestStopping_ProcessIsGone_IsReady() {
	sc := s.scene("killed-service").installed()
	pid := sc.starts("execute")
	stop := sc.stopStepAfter(pid)
	sc.daemon.Kill()
	kit.KillGroup(pid)

	env, _ := sc.killed()

	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.True(env.ProcessAlive(stop))
}

func (s *KilledSuite) TestStopping_ItsFirstStepCouldNotStart_IsTakenBackAndStopped() {
	sc := s.scene("unstartable-stop").installed()
	pid := sc.starts("execute")
	step := sc.stopStepAfter(pid)

	env, client := sc.killed()

	s.Equal(pid, sc.processOf(client, "execute"))
	s.True(env.ProcessAlive(pid))
	kit.KillGroup(step)
	s.Equal(http.StatusAccepted, client.Stop(sc.ns))
	s.Require().NoError(os.WriteFile(filepath.Join(sc.gates, "leave"), nil, 0o600))
	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(pid))
}

func (s *KilledSuite) TestStoppingWithAWindow_IsEnded() {
	sc := s.scene("killed-window").installed()
	pid := sc.starts("execute")
	sc.stopStepAfter(pid)

	env, _ := sc.killed()

	env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(pid))
}

func (s *KilledSuite) TestInstall_IsEndedWithAWindowOrWithout() {
	for _, fixture := range []string{"killed-install", "killed-plain-install"} {
		s.Run(fixture, func() {
			sc := s.scene(fixture)
			pid := sc.pidOf("install")

			env, _ := sc.killed()

			env.WaitForState(s.T(), sc.ns, domain.ArrowStateAbsent, patience)
			s.False(env.ProcessAlive(pid))
		})
	}
}

func (s *KilledSuite) TestUninstall_IsEndedWithAWindowOrWithout() {
	for _, fixture := range []string{"killed-window", "killed-service"} {
		s.Run(fixture, func() {
			sc := s.scene(fixture).installed()
			pid := sc.starts("uninstall")

			env, _ := sc.killed()

			env.WaitForState(s.T(), sc.ns, domain.ArrowStateAbsent, patience)
			s.False(env.ProcessAlive(pid))
		})
	}
}

func (s *KilledSuite) TestMethodBesideTheArrow_IsCancelled_AndTheArrowIsTakenBack() {
	sc := s.scene("killed-service").installed()
	pid := sc.starts("execute")
	beside := sc.starts("backup")

	env, client := sc.killed()

	s.Equal(pid, sc.processOf(client, "execute"))
	rt := kit.WaitForRuntime(s.T(), client, sc.ns, "the end of backup", patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return rt.LastSideReturn != nil
	})
	s.Nil(rt.SideRun)
	s.Equal("cancelled", rt.LastSideReturn.Outcome)
	s.True(env.ProcessAlive(pid))
	s.False(env.ProcessAlive(beside))
}

func (s *KilledSuite) TestTwice_IsTakenBackAgain() {
	sc := s.scene("killed-service").installed()
	pid := sc.starts("execute")
	sc.daemon.Kill()
	sc.daemon = kit.StartKillable(s.T(), "^TestDaemon$", sc.home)
	s.Equal(pid, sc.processOf(sc.daemon.TypedClient(s.T()), "execute"))

	_, client := sc.killed()

	s.Equal(pid, sc.processOf(client, "execute"))
}
