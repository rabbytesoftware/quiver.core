//go:build integration

package output_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	wait     = 60 * time.Second
	printing = "github.com/quiver-test/printing@v1"
	manifest = `schema: "arrow@v0"
metadata:
  name: quiver-test.printing
  description: Prints before and after it is let go
variables:
  - name: KEY
    default: changeme
    sensitive: true
  - name: BEGUN
    default: /dev/null
  - name: LET_GO
    default: /dev/null
targets:
  "*":
    lifecycle:
      execute:
        - type: run
          command: "echo key ${KEY}; echo begun > ${BEGUN}; read go < ${LET_GO}; echo done >&2"
          title: Execute
          timeout: 60s
          exit_on_failure: true
      stop:
        - type: signal
          signal: kill
          title: Stop
          timeout: 5s
          exit_on_failure: false
`
)

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

type OutputSuite struct{ kit.IntegrationSuite }

func TestOutputIntegration(
	t *testing.T,
) {
	suite.Run(t, new(OutputSuite))
}

func (s *OutputSuite) read(
	c *kit.Client,
	query string,
) (int, output.DTO) {
	resp := c.ReadOutput(printing, query)
	defer resp.Body.Close()
	var answer struct {
		Data output.DTO `json:"data"`
	}
	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&answer))
	return resp.StatusCode, answer.Data
}

func (s *OutputSuite) TestOutput_IsReadAndFollowedWithoutItsSecret() {
	env, held := s.NewEnv(), kit.NewHeldStep(s.T())
	client, tc := env.Client(s.T()), env.TypedClient(s.T())
	client.Seed(printing, []byte(manifest)).Body.Close()
	s.Require().Equal(http.StatusAccepted, tc.Install(printing, nil))
	env.WaitForState(s.T(), printing, domain.ArrowStateReady, wait)
	never, _ := s.read(client, "")
	s.Equal(http.StatusNotFound, never)

	vars := held.Vars()
	vars["KEY"] = "hunter22"
	s.Require().Equal(http.StatusAccepted, tc.Execute(printing, "execute", vars))
	held.WaitBegun(s.T())
	env.WaitForActivePID(s.T(), printing, wait)
	_, during := s.read(client, "")
	s.Equal(output.DTO{Method: "execute", Text: "key [redacted]\n", Next: 13, Running: true}, during)

	conn, err := client.FollowOutput(printing, "?since=13")
	s.Require().NoError(err)
	defer conn.Close()
	held.LetGo(s.T())
	var events []output.EventDTO
	for {
		var event output.EventDTO
		if conn.ReadJSON(&event) != nil {
			break
		}
		if event.Event == output.EventEnded || event.Text != "" {
			events = append(events, event)
		}
	}
	s.Equal([]output.EventDTO{{Event: "output", Text: "done\n", Next: 18}, {Event: "ended"}}, events)

	env.WaitForState(s.T(), printing, domain.ArrowStateReady, wait)
	_, after := s.read(client, "?since=6")
	s.Equal(output.DTO{Method: "execute", Text: "\ndone\n", Next: 18}, after, "the rest of a secret isn't given either")
}

func (s *OutputSuite) TestOutput_KeepsItsSecretAfterAStop() {
	env, held := s.NewEnv(), kit.NewHeldStep(s.T())
	client, tc := env.Client(s.T()), env.TypedClient(s.T())
	client.Seed(printing, []byte(manifest)).Body.Close()
	s.Require().Equal(http.StatusAccepted, tc.Install(printing, nil))
	env.WaitForState(s.T(), printing, domain.ArrowStateReady, wait)
	vars := held.Vars()
	vars["KEY"] = "hunter22"
	s.Require().Equal(http.StatusAccepted, tc.Execute(printing, "execute", vars))
	held.WaitBegun(s.T())
	env.WaitForActivePID(s.T(), printing, wait)

	client.Stop(printing).Body.Close()
	env.WaitForState(s.T(), printing, domain.ArrowStateReady, wait)

	_, stopped := s.read(client, "")
	s.Equal("key [redacted]\n", stopped.Text)
}
