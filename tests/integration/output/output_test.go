//go:build integration

package output_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const beside = `    methods:
      reload:
        available_in: [running]
        steps:
          - type: run
            command: "echo beside ${KEY}"
            title: Reload
            timeout: 60s
            exit_on_failure: true
`

const (
	wait     = 60 * time.Second
	printing = "github.com/quiver-test/printing@v1"
	lasting  = "github.com/quiver-test/lasting@v1"
	both     = "github.com/quiver-test/both@v1"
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
          command: "%s"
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
	ns string,
	query string,
) (int, output.DTO) {
	resp := c.ReadOutput(ns, query)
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
	client.Seed(printing, fmt.Appendf(nil, manifest, "echo key ${KEY}; echo begun > ${BEGUN}; read go < ${LET_GO}; echo done >&2")).Body.Close()
	s.Require().Equal(http.StatusAccepted, tc.Install(printing, nil))
	env.WaitForState(s.T(), printing, domain.ArrowStateReady, wait)
	never, _ := s.read(client, printing, "")
	s.Equal(http.StatusNotFound, never)

	vars := held.Vars()
	vars["KEY"] = "hunter22"
	s.Require().Equal(http.StatusAccepted, tc.Execute(printing, "execute", vars))
	held.WaitBegun(s.T())
	env.WaitForActivePID(s.T(), printing, wait)
	_, during := s.read(client, printing, "")
	s.NotEmpty(during.ExecutionID)
	s.Equal(output.DTO{Method: "execute", ExecutionID: during.ExecutionID, Text: "key [redacted]\n", Next: 13, Running: true}, during)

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

	ended := kit.WaitForDetail(s.T(), tc, printing, "the run has ended", wait, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.LastReturn != nil && d.LastReturn.Method == domain.MethodExecute
	})
	_, after := s.read(client, printing, "?since=6")
	s.Equal(output.DTO{Method: "execute", ExecutionID: ended.LastReturn.ExecutionID, Text: "\ndone\n", Next: 18}, after, "the rest of a secret isn't given either")
}

func (s *OutputSuite) TestOutput_OfAProgramThatGoesOnUntilItIsStopped() {
	env := s.NewEnv()
	client, tc := env.Client(s.T()), env.TypedClient(s.T())
	client.Seed(lasting, fmt.Appendf(nil, manifest, "echo key ${KEY}&& sleep 300")).Body.Close()
	s.Require().Equal(http.StatusAccepted, tc.Install(lasting, nil))
	env.WaitForState(s.T(), lasting, domain.ArrowStateReady, wait)
	s.Require().Equal(http.StatusAccepted, tc.Execute(lasting, "execute", map[string]string{"KEY": "hunter22"}))
	env.WaitForActivePID(s.T(), lasting, wait)

	conn, err := client.FollowOutput(lasting, "?since=0")
	s.Require().NoError(err)
	defer conn.Close()
	var printed output.EventDTO
	for printed.Text == "" {
		s.Require().NoError(conn.ReadJSON(&printed))
	}
	s.Equal("key [redacted]", strings.TrimSpace(printed.Text))

	client.Stop(lasting).Body.Close()
	var ended output.EventDTO
	s.Require().NoError(conn.ReadJSON(&ended))
	s.Equal(output.EventDTO{Event: output.EventEnded}, ended)
	env.WaitForState(s.T(), lasting, domain.ArrowStateReady, wait)
	_, stopped := s.read(client, lasting, "")
	s.Equal(output.DTO{Method: "execute", ExecutionID: stopped.ExecutionID, Text: printed.Text, Next: printed.Next}, stopped, "the secret is known after the stop too")
}

func (s *OutputSuite) TestOutput_OfAMethodBesideTheArrowDoesNotMixWithItsOwn() {
	env := s.NewEnv()
	client, tc := env.Client(s.T()), env.TypedClient(s.T())
	client.Seed(both, fmt.Appendf(nil, manifest+beside, "echo own ${KEY}&& sleep 300")).Body.Close()
	s.Require().Equal(http.StatusAccepted, tc.Install(both, nil))
	env.WaitForState(s.T(), both, domain.ArrowStateReady, wait)
	s.Require().Equal(http.StatusAccepted, tc.Execute(both, "execute", map[string]string{"KEY": "hunter22"}))
	env.WaitForActivePID(s.T(), both, wait)

	s.Require().Equal(http.StatusAccepted, tc.Execute(both, "reload", map[string]string{"KEY": "another9"}))
	besideIt := kit.WaitForDetail(s.T(), tc, both, "the method beside it has ended", wait, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.LastReturn != nil && d.LastReturn.Method == "reload"
	})

	_, own := s.read(client, both, "")
	_, reloaded := s.read(client, both, "?method=reload")
	s.Equal("own [redacted]", strings.TrimSpace(own.Text))
	s.True(own.Running)
	s.Equal("beside [redacted]", strings.TrimSpace(reloaded.Text))
	s.False(reloaded.Running)
	s.Equal(besideIt.LastReturn.ExecutionID, reloaded.ExecutionID)
	s.NotEqual(own.ExecutionID, reloaded.ExecutionID)
	client.Stop(both).Body.Close()
	env.WaitForState(s.T(), both, domain.ArrowStateReady, wait)
}
