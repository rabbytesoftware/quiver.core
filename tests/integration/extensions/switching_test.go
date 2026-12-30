//go:build integration

package extensions_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	appKey   = "quiver-test/switched-app"
	themeKey = "quiver-test/switched-theme"

	acceptingThemes = `extensions:
  theme:
    label: Theme
    plural: Themes
    install: {run: "touch ${PARENT_PATH}/*.theme"}
    uninstall: {run: "rm ${PARENT_PATH}/*.theme"}
    execute: {run: ["touch ${PARENT_PATH}/*.run", "echo painted *"]}
`
	switchedApp = `schema: arrow@v0
metadata: {name: app}
` + acceptingThemes + `targets:
  "*":
    lifecycle:
      install: [{type: run, command: "touch app"}]
      update: [{type: run, command: "touch updated"}]
      uninstall: [{type: run, command: "rm app"}]
`
	switchedTheme = `schema: arrow@v0
metadata: {name: theme}
extends: {arrow: quiver.test/quiver-test/switched-app, type: theme}
targets:
  "*":
    lifecycle:
      install: [{type: run, command: "touch ${PARENT_PATH}/dark.theme"}]
      execute: [{type: run, command: "touch ${PARENT_PATH}/${REF}.run"}, {type: run, command: "echo painted ${REF}"}]
      uninstall: [{type: run, command: "rm ${PARENT_PATH}/dark.theme"}]
`
)

func (s *ExtensionsSuite) release(
	key string,
	content string,
	beta string,
) (stable, next string) {
	storer := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(content))
	kit.AddTaggedCommitToRepo(s.T(), storer, "v2.0.0-beta.1", []byte(beta+"# beta\n"))
	s.Repos.Set(key, storer)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	return kit.NSFor(key, "stable"), kit.NSFor(key, "beta")
}

func (s *ExtensionsSuite) installBoth(
	env *kit.Env,
	arrows ...string,
) *kit.TypedClient {
	client := env.TypedClient(s.T())
	for _, ns := range arrows {
		s.Require().Equal(http.StatusCreated, client.Add(ns))
		s.Require().Equal(http.StatusAccepted, client.Install(ns, nil))
		env.WaitForState(s.T(), ns, domain.ArrowStateReady, readyIn)
	}
	return client
}

func (s *ExtensionsSuite) waitRan(
	client *kit.TypedClient,
	ns string,
	method string,
	outcome string,
) dto.ArrowDetailDTO {
	detail := kit.WaitForDetail(s.T(), client, ns, method+" "+outcome, readyIn, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.LastReturn != nil && d.LastReturn.Method == method && d.LastReturn.Outcome == outcome
	})
	kit.WaitForSettled(s.T(), client, ns, readyIn)
	return detail
}

func (s *ExtensionsSuite) inside(
	env *kit.Env,
	parent string,
	name string,
) string {
	root, err := paths.NamespacesAt(env.Home)
	s.Require().NoError(err)
	return filepath.Join(root, filepath.FromSlash(parent), name)
}

func (s *ExtensionsSuite) paint(
	env *kit.Env,
	client *kit.TypedClient,
	ns string,
) {
	s.Require().Equal(http.StatusAccepted, client.Execute(ns, "execute", nil))
	s.waitRan(client, ns, domain.MethodExecute, "success")
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, readyIn)
}

func (s *ExtensionsSuite) printed(
	env *kit.Env,
	ns string,
) string {
	resp := env.Client(s.T()).ReadOutput(ns, "")
	defer func() { _ = resp.Body.Close() }()
	var answer struct {
		Data output.DTO `json:"data"`
	}
	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&answer))
	return answer.Data.Text
}

func (s *ExtensionsSuite) outputsOf(
	env *kit.Env,
	ns string,
) []string {
	logs, err := paths.LogsAt(env.Home)
	s.Require().NoError(err)
	name := fmt.Sprintf("%x", sha256.Sum256([]byte(ns)))[:12]
	found, err := filepath.Glob(filepath.Join(logs, "output", name+"*"))
	s.Require().NoError(err)
	return found
}

func (s *ExtensionsSuite) uninstallBoth(
	env *kit.Env,
	client *kit.TypedClient,
	parent string,
	extension string,
) {
	s.Equal(http.StatusAccepted, client.Uninstall(parent, nil))
	env.WaitForState(s.T(), extension, domain.ArrowStateAbsent, readyIn)
	env.WaitForState(s.T(), parent, domain.ArrowStateAbsent, readyIn)
	s.Empty(s.themesIn(env))
	for _, ns := range []string{extension, parent} {
		s.NotEmpty(s.outputsOf(env, ns))
		s.Equal(http.StatusOK, client.Remove(ns))
		s.Eventually(func() bool { return len(s.outputsOf(env, ns)) == 0 }, readyIn, 10*time.Millisecond, ns)
	}
}

func (s *ExtensionsSuite) TestSwitchParent_ItsExtensionGoesAlong() {
	testCases := []struct {
		name    string
		beta    string
		outcome string
		runs    int
	}{
		{name: "the new version accepts it", beta: switchedApp, outcome: "success", runs: http.StatusAccepted},
		{
			name: "the new version doesn't accept it", beta: strings.Replace(switchedApp, acceptingThemes, "", 1),
			outcome: "success", runs: http.StatusUnprocessableEntity,
		},
		{
			name: "the update fails", beta: strings.Replace(switchedApp, `"touch updated"`, `"exit 1", exit_on_failure: true`, 1),
			outcome: "failed", runs: http.StatusAccepted,
		},
	}
	for _, tc := range testCases {
		s.Run(tc.name, func() {
			stable, beta := s.release(appKey, switchedApp, tc.beta)
			theme, _ := s.release(themeKey, switchedTheme, switchedTheme)
			env := s.NewEnv()
			client := s.installBoth(env, stable, theme)
			s.paint(env, client, theme)

			row, status := client.Switch(stable, "beta", nil)

			s.Require().Equal(http.StatusAccepted, status)
			s.Equal(beta, row)
			s.waitRan(client, beta, domain.MethodUpdate, tc.outcome)
			s.NotContains(env.StateHistory(theme), string(domain.ArrowStateUninstalling))
			detail, _ := client.GetDetail(theme)
			s.Equal(beta, detail.Parent)
			s.FileExists(s.inside(env, beta, "dark.theme"))
			s.Equal("painted v1.0.0\n", s.printed(env, theme))
			s.Empty(s.outputsOf(env, stable))
			ran := s.inside(env, beta, "v1.0.0.run")
			s.Require().NoError(os.Remove(ran))
			s.Equal(tc.runs, client.Execute(theme, "execute", nil))
			if tc.runs == http.StatusAccepted {
				s.Eventually(func() bool { _, err := os.Stat(ran); return err == nil }, readyIn, 10*time.Millisecond)
				env.WaitForState(s.T(), theme, domain.ArrowStateReady, readyIn)
			}
			s.uninstallBoth(env, client, beta, theme)
			env.Close()
		})
	}
}

func (s *ExtensionsSuite) TestSwitchExtension_StaysInItsParent() {
	parent, _ := s.release(appKey, switchedApp, switchedApp)
	stable, beta := s.release(themeKey, switchedTheme, switchedTheme)
	env := s.NewEnv()
	client := s.installBoth(env, parent, stable)
	s.paint(env, client, stable)

	_, status := client.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	kit.WaitForDetail(s.T(), client, beta, "the new version", readyIn, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.ResolvedRef == "v2.0.0-beta.1" && d.State == string(domain.ArrowStateReady) && d.Parent == parent
	})
	kit.WaitForSettled(s.T(), client, beta, readyIn)
	s.Equal("painted v1.0.0\n", s.printed(env, beta))
	s.Empty(s.outputsOf(env, stable))
	s.paint(env, client, beta)
	s.FileExists(s.inside(env, parent, "v2.0.0-beta.1.run"))
	s.uninstallBoth(env, client, parent, beta)
}

func (s *ExtensionsSuite) TestSwitchExtension_ToAVersionItsParentRefuses_ChangesNothing() {
	parent, _ := s.release(appKey, switchedApp, switchedApp)
	stable, _ := s.release(themeKey, switchedTheme, strings.Replace(switchedTheme, `"touch ${PARENT_PATH}/dark.theme"`, `"rm -r x"`, 1))
	env := s.NewEnv()
	client := s.installBoth(env, parent, stable)

	refused := s.read(env.Client(s.T()).Switch(stable, "beta", nil), http.StatusUnprocessableEntity)

	s.Equal("extension_not_accepted", refused.Code)
	detail, status := client.GetDetail(stable)
	s.Equal(http.StatusOK, status)
	s.Equal(string(domain.ArrowStateReady), detail.State)
	s.Equal(parent, detail.Parent)
	s.Equal("v1.0.0", detail.ResolvedRef)
}
