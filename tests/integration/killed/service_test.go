//go:build integration

package killed_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func followedPorts(
	owner string,
) (kit.EnvOption, <-chan []string) {
	reports := make(chan []string, 64)
	router := &mocks.Netbridge{OnExpose: func(
		of string,
		names []string,
	) {
		if of == owner {
			reports <- slices.Clone(names)
		}
	}}
	return kit.WithNetbridge(router), reports
}

func (s *KilledSuite) TestRunningWithAWindow_OnceItEnds_ItsServiceIsStoppedToo() {
	sc := s.scene("window-with-service").installed()
	service := kit.NSFor("quiver-test/service-b", "v1")
	gates := s.T().TempDir()
	s.Require().NoError(syscall.Mkfifo(filepath.Join(gates, "leave"), 0o600))
	s.Require().Equal(http.StatusAccepted, sc.client.Execute(sc.ns, "execute", map[string]string{"GATES": gates}))
	window := sc.pidOf("execute")
	kit.WaitForOutput(s.T(), sc.client, sc.ns, "execute", "serving on", patience)
	serving := kit.WaitForRuntime(s.T(), sc.client, service, "the process of the service", patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return pidIn(rt, "execute") > 0
	}).ActiveRun.PID
	s.T().Cleanup(func() { kit.KillGroup(serving) })

	router, ports := followedPorts(service)
	env, _ := sc.killed(router)
	s.Equal([]string{"TEST_PORT"}, <-ports)
	s.True(env.ProcessAlive(window))
	s.True(env.ProcessAlive(serving))

	s.Require().NoError(os.WriteFile(filepath.Join(gates, "leave"), nil, 0o600))

	env.WaitForState(s.T(), service, domain.ArrowStateReady, patience)
	s.False(env.ProcessAlive(window))
	s.False(env.ProcessAlive(serving))
	for names := range ports {
		if len(names) == 0 {
			return
		}
	}
}
