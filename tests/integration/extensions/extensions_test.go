//go:build integration

package extensions_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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

const runningSteps = `install: [{type: run, command: "touch x"}], uninstall: [{type: run, command: "rm x"}], execute: [{type: run, command: "sleep 300"}], stop: [{type: signal, signal: kill}]`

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

func (s *ExtensionsSuite) TestExtension_ThatRuns_KeepsNoServiceOfItsParent() {
	const service = "github.com/quiver-test/ext-service@v1"
	env := s.NewEnv()
	client := env.Client(s.T())
	for _, arrow := range []struct{ ns, manifest string }{
		{service, `schema: arrow@v0
metadata: {name: service}
targets: {"*": {lifecycle: {` + runningSteps + `}}}
`},
		{app, `schema: arrow@v0
metadata: {name: app}
extensions: {theme: {label: Theme, plural: Themes, install: {run: "touch *"}, uninstall: {run: "rm *"}, execute: {run: "sleep *"}, stop: {}}}
targets: {"*": {services: ["` + service + `"], lifecycle: {` + runningSteps + `}}}
`},
		{extension, `schema: arrow@v0
metadata: {name: theme}
extends: {arrow: github.com/quiver-test/ext-app, type: theme}
targets: {"*": {lifecycle: {` + runningSteps + `}}}
`},
	} {
		s.read(client.Seed(arrow.ns, []byte(arrow.manifest)), http.StatusCreated)
		s.read(client.Install(arrow.ns, nil), http.StatusAccepted)
		env.WaitForState(s.T(), arrow.ns, domain.ArrowStateReady, readyIn)
	}
	for _, ns := range []string{app, extension} {
		s.read(client.Execute(ns, "_execute", nil), http.StatusAccepted)
		env.WaitForState(s.T(), ns, domain.ArrowStateRunning, readyIn)
	}
	env.WaitForState(s.T(), service, domain.ArrowStateRunning, readyIn)

	s.read(client.Stop(app), http.StatusAccepted)
	env.WaitForState(s.T(), app, domain.ArrowStateReady, readyIn)
	env.WaitForState(s.T(), service, domain.ArrowStateReady, readyIn)

	s.read(client.Uninstall(app, nil), http.StatusAccepted)
	env.WaitForState(s.T(), extension, domain.ArrowStateAbsent, readyIn)
	env.WaitForState(s.T(), app, domain.ArrowStateAbsent, readyIn)
}

func (s *ExtensionsSuite) TestUninstallParent_TheServiceOfItsExtensionGoesToo() {
	service := kit.NSFor("quiver-test/service-b", "v1")
	needing := `schema: arrow@v0
metadata: {name: theme}
extends: {arrow: github.com/quiver-test/ext-app, type: theme}
targets: {"*": {services: ["` + service + `"], lifecycle: {` + runningSteps + `}}}
`
	accepting := `schema: arrow@v0
metadata: {name: app}
extensions: {theme: {label: Theme, plural: Themes, allow: [dependencies], install: {run: "touch *"}, uninstall: {run: "rm *"}, execute: {run: "sleep *"}, stop: {}}}
targets: {"*": {lifecycle: {` + runningSteps + `}}}
`
	testCases := []struct {
		name     string
		isWanted bool
		runs     bool
		want     domain.ArrowState
	}{
		{name: "it runs", runs: true, want: domain.ArrowStateAbsent},
		{name: "it doesn't run", want: domain.ArrowStateAbsent},
		{name: "a person installed the service", isWanted: true, runs: true, want: domain.ArrowStateReady},
	}
	for _, tc := range testCases {
		s.Run(tc.name, func() {
			env := s.NewEnv()
			client := env.Client(s.T())
			s.read(client.Seed(app, []byte(accepting)), http.StatusCreated)
			s.read(client.Seed(extension, []byte(needing)), http.StatusCreated)
			if tc.isWanted {
				s.read(client.Add(service), http.StatusCreated)
				s.read(client.Install(service, nil), http.StatusAccepted)
				env.WaitForState(s.T(), service, domain.ArrowStateReady, readyIn)
			}
			for _, ns := range []string{app, extension} {
				s.read(client.Install(ns, nil), http.StatusAccepted)
				env.WaitForState(s.T(), ns, domain.ArrowStateReady, readyIn)
			}
			if tc.runs {
				s.read(client.Execute(extension, "_execute", nil), http.StatusAccepted)
				env.WaitForState(s.T(), extension, domain.ArrowStateRunning, readyIn)
				env.WaitForState(s.T(), service, domain.ArrowStateRunning, readyIn)
			}

			s.read(client.Uninstall(app, nil), http.StatusAccepted)

			env.WaitForState(s.T(), extension, domain.ArrowStateAbsent, readyIn)
			env.WaitForState(s.T(), app, domain.ArrowStateAbsent, readyIn)
			env.WaitForState(s.T(), service, tc.want, readyIn)
		})
	}
}

func (s *ExtensionsSuite) TestUninstallParent_ItsClientLeaves_BothGoAnyway() {
	env := s.NewEnv()
	client := env.Client(s.T())
	held := kit.NewHeldStep(s.T())
	slow := `schema: arrow@v0
metadata: {name: theme}
extends: {arrow: github.com/quiver-test/ext-app, type: theme}
targets:
  "*":
    lifecycle:
      install: [{type: run, command: touch x}]
      uninstall: [{type: run, command: 'echo begun > "BEGUN"; read line < "LET_GO"'}]
`
	accepting := `schema: arrow@v0
metadata: {name: app}
extensions: {theme: {label: Theme, plural: Themes, install: {run: "touch *"}, uninstall: {run: 'echo begun > "BEGUN"; read line < "LET_GO"'}}}
targets: {"*": {lifecycle: {install: [{type: run, command: "touch x"}], uninstall: [{type: run, command: "rm x"}]}}}
`
	for name, pipe := range held.Vars() {
		slow = strings.ReplaceAll(slow, `"`+name+`"`, `"`+pipe+`"`)
		accepting = strings.ReplaceAll(accepting, `"`+name+`"`, `"`+pipe+`"`)
	}
	for _, arrow := range []struct{ ns, manifest string }{{app, accepting}, {extension, slow}} {
		s.read(client.Seed(arrow.ns, []byte(arrow.manifest)), http.StatusCreated)
		s.read(client.Install(arrow.ns, nil), http.StatusAccepted)
		env.WaitForState(s.T(), arrow.ns, domain.ArrowStateReady, readyIn)
	}
	asking, leave := context.WithCancel(context.Background())
	defer leave()
	request, err := http.NewRequestWithContext(asking, http.MethodPost, env.URL+"/v0/runtime/"+url.PathEscape(app)+"/uninstall", nil)
	s.Require().NoError(err)
	left := make(chan error, 1)
	go func() {
		resp, err := env.HTTPClient(readyIn).Do(request)
		if err == nil {
			err = resp.Body.Close()
		}
		left <- err
	}()
	held.WaitBegun(s.T())

	leave()
	s.Require().ErrorIs(<-left, context.Canceled)
	held.LetGo(s.T())

	env.WaitForState(s.T(), extension, domain.ArrowStateAbsent, readyIn)
	env.WaitForState(s.T(), app, domain.ArrowStateAbsent, readyIn)
}
