//go:build integration

package output_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const patience = 60 * time.Second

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

type printer struct {
	s   *OutputSuite
	env *kit.Env
	tc  *kit.TypedClient
	ns  string
}

func (s *OutputSuite) printer() *printer {
	env := s.NewEnv()
	p := &printer{s: s, env: env, tc: env.TypedClient(s.T()), ns: kit.NSFor("quiver-test/printer", "v1")}
	s.Require().Equal(http.StatusCreated, p.tc.Add(p.ns))
	s.Require().Equal(http.StatusAccepted, p.tc.Install(p.ns, nil))
	env.WaitForState(s.T(), p.ns, domain.ArrowStateReady, patience)
	return p
}

func (p *printer) starts(
	method string,
) {
	p.s.Require().Equal(http.StatusAccepted, p.tc.Execute(p.ns, method, nil))
}

func (p *printer) running() {
	p.starts("execute")
	p.env.WaitForState(p.s.T(), p.ns, domain.ArrowStateRunning, patience)
}

func (p *printer) follow(
	method string,
) <-chan outputdto.EventDTO {
	conn, err := p.env.Client(p.s.T()).DialOutput(p.ns, method)
	p.s.Require().NoError(err)
	p.s.T().Cleanup(func() { _ = conn.Close() })
	p.s.Require().NoError(conn.SetReadDeadline(time.Now().Add(patience)))

	events := make(chan outputdto.EventDTO)
	go passOn(conn, events)
	return events
}

func passOn(
	conn *websocket.Conn,
	events chan<- outputdto.EventDTO,
) {
	defer close(events)
	for {
		_, message, err := conn.ReadMessage()
		var event outputdto.EventDTO
		if err != nil || json.Unmarshal(message, &event) != nil {
			return
		}
		events <- event
	}
}

func textOf(
	event outputdto.EventDTO,
) string {
	if event.Text == nil {
		return ""
	}
	return *event.Text
}

func textUntilEnded(
	events <-chan outputdto.EventDTO,
) (string, bool) {
	var text strings.Builder
	for event := range events {
		text.WriteString(textOf(event))
		if event.Event == "ended" {
			return text.String(), true
		}
	}
	return text.String(), false
}

func (s *OutputSuite) TestFollow_FromTheStartToTheStop() {
	p := s.printer()
	p.running()
	events := p.follow("execute")
	var seen string
	for seen != "serving\n" {
		event, open := <-events
		s.Require().True(open)
		seen += textOf(event)
	}

	s.Equal(http.StatusAccepted, p.tc.Stop(p.ns))
	rest, ended := textUntilEnded(events)

	s.Empty(rest)
	s.True(ended)
}

func (s *OutputSuite) TestBesideARunningArrow_HasItsOwnOutputAndEnd() {
	p := s.printer()
	p.running()

	p.starts("backup")
	rt := kit.WaitForRuntime(s.T(), p.tc, p.ns, "the end of backup", patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return rt.LastSideReturn != nil
	})

	saved, _ := p.tc.Output(p.ns, "backup")
	serving, _ := p.tc.Output(p.ns, "execute")
	s.Equal("running", rt.State)
	s.Equal("success", rt.LastSideReturn.Outcome)
	s.Equal(outputdto.DTO{Method: "backup", ExecutionID: rt.LastSideReturn.ExecutionID, Text: "saved\n"}, saved)
	s.Equal(outputdto.DTO{Method: "execute", ExecutionID: serving.ExecutionID, Text: "serving\n", Running: true}, serving)
}

func (p *printer) followToTheEnd(
	method string,
) string {
	followed, ended := textUntilEnded(p.follow(method))
	for !ended {
		followed, ended = textUntilEnded(p.follow(method))
	}
	return followed
}

func (s *OutputSuite) TestPrintsALotWithoutALine_KeepsTheEnd() {
	p := s.printer()

	p.starts("flood")
	p.env.WaitForState(s.T(), p.ns, domain.ArrowStateRunning, patience)
	followed := p.followToTheEnd("flood")
	got, _ := p.tc.Output(p.ns, "flood")

	s.True(strings.HasSuffix(followed, "alast\n"))
	s.True(strings.HasSuffix(got.Text, "alast\n"))
	s.True(got.Truncated)
	s.Less(len(got.Text), 30_000_000)
	s.False(got.Running)
}

func (s *OutputSuite) TestStepFails_LastLinesSayWhy() {
	p := s.printer()

	p.starts("break")
	rt := kit.WaitForRuntime(s.T(), p.tc, p.ns, "the end of break", patience, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return rt.LastReturn != nil && rt.LastReturn.Method == "break"
	})

	s.Equal("failed", rt.LastReturn.Outcome)
	s.Equal("one\nNo space left on device\n", rt.LastReturn.Steps[0].Output)
}

func (s *OutputSuite) TestNothingToRead_IsNotFound() {
	p := s.printer()

	_, neverRan := p.tc.Output(p.ns, "backup")
	_, noArrow := p.tc.Output(kit.NSFor("quiver-test/nobody", "v1"), "execute")
	_, err := p.env.Client(s.T()).DialOutput(p.ns, "backup")

	s.Equal(http.StatusNotFound, neverRan)
	s.Equal(http.StatusNotFound, noArrow)
	s.Error(err)
}
