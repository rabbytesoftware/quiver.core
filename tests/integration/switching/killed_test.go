//go:build integration

package switching_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type DaemonSuite struct{ kit.IntegrationSuite }

func TestDaemon(
	t *testing.T,
) {
	suite.Run(t, new(DaemonSuite))
}

func (s *DaemonSuite) TestServes() {
	kit.ServeKillable(&s.IntegrationSuite, kit.WithAppWatch(time.Hour))
}

func hasProcess(
	runtime dto.ArrowRuntimeDTO,
) bool {
	return runtime.ActiveRun != nil && runtime.ActiveRun.PID > 0
}

func (s *SwitchingSuite) TestSwitch_CoreIsKilledInItsSteps_NothingMoved() {
	home := kit.ShortTempDir(s.T())
	first, second := kit.NSFor("quiver-test/killed-switch", "v1"), kit.NSFor("quiver-test/killed-switch", "v2")
	added := kit.NSFor("quiver-test/tool-a", "v1")
	daemon := kit.StartKillable(s.T(), "^TestDaemon$", home)
	typed, quiver := daemon.TypedClient(s.T()), daemon.CLIClient(s.T())
	s.Require().Equal(http.StatusCreated, typed.Add(first))
	s.wait(quiver, kit.Begin(s.T(), quiver, first, "install"), "done")
	jobID := s.begin(quiver, first, "v2")
	running := kit.WaitForRuntime(s.T(), typed, first, "the process of its step", patience, hasProcess)
	s.T().Cleanup(func() { kit.KillGroup(running.ActiveRun.PID) })

	daemon.Kill()
	env := s.NewEnvWithHome(home)

	quiver, typed = env.CLIClient(s.T()), env.TypedClient(s.T())
	job := s.wait(quiver, jobID, "failed")
	s.Equal("interrupted", job.Failure.Code)
	s.requireStates(env, map[string]domain.ArrowState{first: domain.ArrowStateReady, added: domain.ArrowStateAbsent})
	s.Equal("1\n", s.contentOf(s.folderOf(env, first), "version"))
	detail, _ := typed.GetDetail(first)
	s.Equal("killed-switch 1", detail.Name)
	s.Require().Equal(http.StatusCreated, typed.Add(second), "the name is free again")
}
