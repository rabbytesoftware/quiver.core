//go:build integration

package startable_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const patience = 120 * time.Second

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

type StartableSuite struct{ kit.IntegrationSuite }

func TestStartableIntegration(
	t *testing.T,
) {
	suite.Run(t, new(StartableSuite))
}

func (s *StartableSuite) TestStartable_InstallThatPlacesNoApp_IsRefusedBeforeAnythingRuns() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/places-no-app", "v1")
	arrows := s.listen(env)
	s.Require().Equal(http.StatusCreated, tc.Add(ns))
	s.awaitStartable(arrows, ns, true)

	s.Require().Equal(http.StatusAccepted, tc.Install(ns, nil))
	s.awaitStartable(arrows, ns, false)
	s.Equal([]bool{false, false}, s.listed(tc))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, patience)
	s.Equal([]string{"install", "update", "stop", "uninstall"}, s.methods(tc, ns))

	refused := env.Client(s.T()).Execute(ns, "execute", nil)
	defer refused.Body.Close()
	var answer map[string]any
	s.Require().NoError(json.NewDecoder(refused.Body).Decode(&answer))
	s.Equal(http.StatusUnprocessableEntity, refused.StatusCode)
	s.Equal(map[string]any{
		"success":   false,
		"error":     "the arrow installed no app that could be started",
		"code":      "no_app",
		"namespace": ns,
	}, answer)
	s.NotContains(env.StateHistory(ns), string(domain.ArrowStateRunning))

	s.Require().Equal(http.StatusAccepted, tc.Uninstall(ns, nil))
	s.awaitStartable(arrows, ns, true)
}

func (s *StartableSuite) TestStartable_InstallThatPlacesAnApp_Starts() {
	if runtime.GOOS == "windows" {
		s.T().Skip("the fixture's app is a shell script")
	}
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/places-an-app", "v1")
	s.Require().Equal(http.StatusCreated, tc.Add(ns))
	s.Require().Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, patience)
	s.Equal([]bool{true, true}, s.listed(tc))
	s.Equal([]string{"install", "update", "execute", "stop", "uninstall"}, s.methods(tc, ns))
	runs, err := env.Client(s.T()).DialRuntime(ns)
	s.Require().NoError(err)
	defer runs.Close()

	s.Require().Equal(http.StatusAccepted, tc.Execute(ns, "execute", nil))

	s.Equal("success", s.awaitStartEnded(runs))
	s.Equal([]bool{true, true}, s.listed(tc))
}

func (s *StartableSuite) TestStartable_StartThatFindsNoApp_IsNotOfferedAgain() {
	if runtime.GOOS != "linux" {
		s.T().Skip("the app stays in the arrow's folder on Linux only")
	}
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/places-an-app", "v1")
	arrows := s.listen(env)
	s.Require().Equal(http.StatusCreated, tc.Add(ns))
	s.Require().Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, patience)
	namespaces, err := paths.NamespacesAt(env.Home)
	s.Require().NoError(err)
	s.Require().NoError(os.Remove(filepath.Join(namespaces, filepath.FromSlash(ns), "app")))
	runs, err := env.Client(s.T()).DialRuntime(ns)
	s.Require().NoError(err)
	defer runs.Close()

	s.Require().Equal(http.StatusAccepted, tc.Execute(ns, "execute", nil))

	s.awaitStartable(arrows, ns, false)
	s.Equal("failed", s.awaitStartEnded(runs))
	s.Equal([]bool{false, false}, s.listed(tc))
	s.Equal(http.StatusUnprocessableEntity, tc.Execute(ns, "execute", nil))
}

func (s *StartableSuite) listen(
	env *kit.Env,
) *websocket.Conn {
	arrows, err := env.Client(s.T()).DialArrows()
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = arrows.Close() })
	s.Require().NoError(arrows.SetReadDeadline(time.Now().Add(patience)))
	return arrows
}

func (s *StartableSuite) awaitStartable(
	arrows *websocket.Conn,
	ns string,
	want bool,
) {
	var told dto.ArrowEventDTO
	for told.Namespace != ns || told.Startable == nil || *told.Startable != want {
		told = dto.ArrowEventDTO{}
		s.Require().NoError(arrows.ReadJSON(&told))
	}
}

func (s *StartableSuite) awaitStartEnded(
	runs *websocket.Conn,
) string {
	s.Require().NoError(runs.SetReadDeadline(time.Now().Add(patience)))
	var told dto.ArrowRuntimeDTO
	for told.LastReturn == nil || told.LastReturn.Method != domain.MethodExecute {
		told = dto.ArrowRuntimeDTO{}
		s.Require().NoError(runs.ReadJSON(&told))
	}
	return told.LastReturn.Outcome
}

func (s *StartableSuite) listed(
	tc *kit.TypedClient,
) []bool {
	items, status := tc.List()
	s.Require().Equal(http.StatusOK, status)
	s.Require().Len(items, 1)
	s.Require().Len(items[0].Versions, 1)
	return []bool{items[0].Startable, items[0].Versions[0].Startable}
}

func (s *StartableSuite) methods(
	tc *kit.TypedClient,
	ns string,
) []string {
	detail, status := tc.GetDetail(ns)
	s.Require().Equal(http.StatusOK, status)
	names := make([]string, len(detail.Methods))
	for i, method := range detail.Methods {
		names[i] = method.Name
	}
	return names
}
