//go:build integration

package stopping_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const patience = 120 * time.Second

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

type StoppingSuite struct{ kit.IntegrationSuite }

func TestStoppingIntegration(
	t *testing.T,
) {
	suite.Run(t, new(StoppingSuite))
}

type scene struct {
	s      *StoppingSuite
	env    *kit.Env
	client *kit.TypedClient
	ns     string
	gates  string
	said   *kit.Voice
}

func (s *StoppingSuite) installed(
	ns string,
	opts ...kit.EnvOption,
) *scene {
	env := s.NewEnv(opts...)
	gates := kit.Pipes(s.T(), "said", "asked", "leave")
	sc := &scene{s: s, env: env, client: env.TypedClient(s.T()), ns: ns, gates: gates, said: kit.Listen(s.T(), gates, "said")}
	s.Require().Equal(http.StatusCreated, sc.client.Add(ns))
	s.Require().Equal(http.StatusAccepted, sc.client.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, patience)
	return sc
}

func (sc *scene) starts() int {
	sc.s.Require().Equal(http.StatusAccepted, sc.client.Execute(sc.ns, "execute", map[string]string{"GATES": sc.gates}))
	pid := sc.pid()
	sc.s.T().Cleanup(func() { kit.KillGroup(pid) })
	sc.said.Said(sc.s.T(), sc.client, sc.ns, patience)
	return pid
}

func (sc *scene) pid() int {
	rt := kit.WaitForRuntime(sc.s.T(), sc.client, sc.ns, "a process", patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return rt.ActiveRun != nil && rt.ActiveRun.PID > 0
	})
	return rt.ActiveRun.PID
}

func (sc *scene) listen() *websocket.Conn {
	conn, err := sc.env.Client(sc.s.T()).DialRuntime(sc.ns)
	sc.s.Require().NoError(err)
	sc.s.T().Cleanup(func() { _ = conn.Close() })
	sc.s.Require().NoError(conn.SetReadDeadline(time.Now().Add(patience)))
	return conn
}

func (sc *scene) returned(
	conn *websocket.Conn,
	method string,
) dto.ArrowRuntimeDTO {
	for {
		_, message, err := conn.ReadMessage()
		sc.s.Require().NoError(err)
		var rt dto.ArrowRuntimeDTO
		sc.s.Require().NoError(json.Unmarshal(message, &rt))
		if rt.LastReturn != nil && rt.LastReturn.Method == method {
			return rt
		}
	}
}

func (s *StoppingSuite) TestProgramGoesOn_TheArrowRunsAndEveryoneIsTold() {
	sc := s.installed(kit.NSFor("quiver-test/stubborn-service", "v1"))
	pid := sc.starts()
	live := sc.listen()

	s.Equal(http.StatusAccepted, sc.client.Stop(sc.ns))
	told := sc.returned(live, domain.MethodStop)

	s.Equal("running", told.State)
	s.Equal(pid, told.ActiveRun.PID)
	s.Equal("failed", told.LastReturn.Outcome)
	s.Contains(*told.LastReturn.Steps[0].Error, "still running")
	s.True(sc.env.ProcessAlive(pid))
	s.Equal(http.StatusUnprocessableEntity, sc.client.Execute(sc.ns, "execute", nil))

	s.Equal(http.StatusAccepted, sc.client.Stop(sc.ns))
	kit.KillGroup(pid)
	sc.env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
}

func (s *StoppingSuite) TestProgramGoesOn_ItsRunGoesOnWithTheNextStep() {
	sc := s.installed(kit.NSFor("quiver-test/two-programs", "v1"))
	pid := sc.starts()
	live := sc.listen()
	s.Require().Equal(http.StatusAccepted, sc.client.Stop(sc.ns))
	s.Require().Equal("failed", sc.returned(live, domain.MethodStop).LastReturn.Outcome)

	s.Require().NoError(os.WriteFile(filepath.Join(sc.gates, "leave"), nil, 0o600))

	s.Equal("second\n", sc.said.Said(s.T(), sc.client, sc.ns, patience))
	told := sc.returned(live, domain.MethodExecute)
	s.Equal("ready", told.State)
	s.Equal("success", told.LastReturn.Outcome)
	s.False(sc.env.ProcessAlive(pid))
}

func (s *StoppingSuite) TestProgramGoesOn_AnUpdateIsRefused() {
	const key = "quiver-test/stubborn-upgrade"
	next := s.release(key, kit.ReadFixture(s.T(), filepath.Join("stubborn-service", "arrow.yaml")))
	sc := s.installed(kit.NSForGlob(key, "v*"))
	pid := sc.starts()
	next()

	s.Equal(http.StatusUnprocessableEntity, sc.client.Execute(sc.ns, domain.MethodUpdate, nil))

	detail, _ := sc.client.GetDetail(sc.ns)
	s.Equal("running", detail.State)
	s.Equal("v1", detail.ResolvedRef)
	s.True(sc.env.ProcessAlive(pid))
}

func (s *StoppingSuite) TestAppOpenedByHand_IsTakenOverAndStopped() {
	sc := s.installed(kit.NSFor("quiver-test/opened-app", "v1"), kit.WithAppWatch(time.Hour))
	app := exec.Command(kit.PlacedProgram(s.T(), sc.env.Home, "sleep"), "3600")
	s.Require().NoError(app.Start())
	s.T().Cleanup(func() { _ = app.Process.Kill() })

	s.Require().Equal(http.StatusUnprocessableEntity, sc.client.Execute(sc.ns, "execute", nil))
	s.Require().Equal(app.Process.Pid, sc.pid())
	s.Require().Equal(http.StatusAccepted, sc.client.Stop(sc.ns))

	s.ErrorContains(app.Wait(), "terminated")
	sc.env.WaitForState(s.T(), sc.ns, domain.ArrowStateReady, patience)
}
