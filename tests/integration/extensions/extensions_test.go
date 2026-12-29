//go:build integration

package extensions_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	app       = "github.com/quiver-test/ext-app@v1"
	extension = "github.com/quiver-test/ext-theme@v1"
	readyIn   = 60 * time.Second

	appManifest = `schema: arrow@v0
metadata: {name: ext app}
extensions:
  theme:
    label: Theme
    plural: Themes
    install: {run: "touch ${PARENT_PATH}/*.theme"}
    uninstall: {run: "rm ${PARENT_PATH}/*.theme"}
targets:
  "*":
    lifecycle:
      install: [{type: run, command: touch app}]
      uninstall: [{type: run, command: rm app}]
`
	extensionManifest = `schema: arrow@v0
metadata: {name: ext theme}
extends: {arrow: github.com/quiver-test/ext-app, type: theme}
targets:
  "*":
    lifecycle:
      install: [{type: run, command: "touch ${PARENT_PATH}/dark-${REF}.theme"}]
      uninstall: [{type: run, command: "rm ${PARENT_PATH}/dark-${REF}.theme"}]
`
)

func TestMain(m *testing.M) { kit.Main(m) }

type ExtensionsSuite struct{ kit.IntegrationSuite }

func TestExtensionsIntegration(t *testing.T) {
	suite.Run(t, new(ExtensionsSuite))
}

type answer struct {
	Code   string `json:"code"`
	Detail struct {
		Namespaces []string            `json:"namespaces"`
		Removed    []string            `json:"removed"`
		Problems   []map[string]string `json:"problems"`
	} `json:"detail"`
}

func (s *ExtensionsSuite) read(
	resp *http.Response,
	status int,
) answer {
	s.T().Helper()
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	s.Require().NoError(err)
	s.Require().Equal(status, resp.StatusCode, string(body))
	var got answer
	s.Require().NoError(json.Unmarshal(body, &got), string(body))
	return got
}

func (s *ExtensionsSuite) themesIn(
	env *kit.Env,
) []string {
	var found []string
	err := filepath.WalkDir(env.Home, func(path string, _ os.DirEntry, err error) error {
		if filepath.Ext(path) == ".theme" {
			found = append(found, filepath.Base(path))
		}
		return err
	})
	s.Require().NoError(err)
	return found
}

func (s *ExtensionsSuite) TestExtension_LivesInItsParent() {
	env := s.NewEnv()
	client := env.Client(s.T())
	s.read(client.Seed(app, []byte(appManifest)), http.StatusCreated)
	s.read(client.Seed(extension, []byte(extensionManifest)), http.StatusCreated)

	refused := s.read(client.Install(extension, nil), http.StatusUnprocessableEntity)
	s.Equal("extension_parent_missing", refused.Code)
	s.Equal([]string{"github.com/quiver-test/ext-app"}, refused.Detail.Namespaces)

	s.read(client.Install(app, nil), http.StatusAccepted)
	env.WaitForState(s.T(), app, domain.ArrowStateReady, readyIn)
	s.read(client.Install(extension, nil), http.StatusAccepted)
	env.WaitForState(s.T(), extension, domain.ArrowStateReady, readyIn)
	s.Equal([]string{"dark-v1.theme"}, s.themesIn(env))

	held := s.read(client.Remove(app), http.StatusUnprocessableEntity)
	s.Equal("dependents_exist", held.Code)
	s.Equal([]string{extension}, held.Detail.Namespaces)

	s.read(client.Uninstall(extension, nil), http.StatusAccepted)
	env.WaitForState(s.T(), extension, domain.ArrowStateAbsent, readyIn)
	s.Empty(s.themesIn(env))
}

func (s *ExtensionsSuite) TestUninstallParent_TakesItsExtensions() {
	env := s.NewEnv()
	client := env.Client(s.T())
	for _, arrow := range []struct{ ns, manifest string }{{app, appManifest}, {extension, extensionManifest}} {
		s.read(client.Seed(arrow.ns, []byte(arrow.manifest)), http.StatusCreated)
		s.read(client.Install(arrow.ns, nil), http.StatusAccepted)
		env.WaitForState(s.T(), arrow.ns, domain.ArrowStateReady, readyIn)
	}

	s.read(client.Uninstall(app, nil), http.StatusAccepted)

	env.WaitForState(s.T(), extension, domain.ArrowStateAbsent, readyIn)
	env.WaitForState(s.T(), app, domain.ArrowStateAbsent, readyIn)
	s.Empty(s.themesIn(env))
	s.read(client.Remove(app), http.StatusOK)
}

func (s *ExtensionsSuite) TestExtension_ThatDoesNotFit_IsNotAdded() {
	env := s.NewEnv()
	client := env.Client(s.T())
	s.read(client.Seed(app, []byte(appManifest)), http.StatusCreated)
	other := `schema: arrow@v0
metadata: {name: other}
extends: {arrow: github.com/quiver-test/ext-app, type: theme}
targets: {"*": {lifecycle: {install: [{type: run, command: "touch x"}], uninstall: [{type: run, command: "rm ${PARENT_PATH}/x.theme"}]}}}
`

	refused := s.read(client.Seed(extension, []byte(other)), http.StatusUnprocessableEntity)

	s.Equal("extension_not_accepted", refused.Code)
	s.Require().Len(refused.Detail.Problems, 1)
	s.Equal("step_not_allowed", refused.Detail.Problems[0]["rule"])
}

func (s *ExtensionsSuite) TestExtension_WithAnotherTextForThisSystem_IsNotAdded() {
	env := s.NewEnv()
	client := env.Client(s.T())
	s.read(client.Seed(app, []byte(appManifest)), http.StatusCreated)
	written := func(install string) []byte {
		return []byte(`schema: arrow@v0
metadata: {name: other}
extends: {arrow: github.com/quiver-test/ext-app, type: theme}
targets: {"*": {lifecycle: {install: [` + install + `], uninstall: [{type: run, command: "rm ${PARENT_PATH}/x.theme"}]}}}
`)
	}
	system := domain.CurrentOS().String()

	command := s.read(client.Seed(extension, written(
		`{type: run, command: {default: "touch ${PARENT_PATH}/x.theme", `+system+`: "touch /tmp/x"}}`,
	)), http.StatusUnprocessableEntity)
	folder := s.read(client.Seed(extension, written(
		`{type: fetch, url: "https://a/b", to: {default: ./x, `+system+`: ../x}}`,
	)), http.StatusUnprocessableEntity)

	s.Equal("extension_not_accepted", command.Code)
	s.Equal("step_not_allowed", command.Detail.Problems[0]["rule"])
	s.Equal("invalid_manifest", folder.Code)
	rows, status := env.TypedClient(s.T()).List()
	s.Equal(http.StatusOK, status)
	s.Require().Len(rows, 1)
	s.Equal("github.com/quiver-test/ext-app", rows[0].Namespace)
}
