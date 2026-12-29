//go:build integration

package extensions_test

import (
	"net/http"
	"path/filepath"
	"strings"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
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
    execute: {run: "touch ${PARENT_PATH}/*.run"}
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
      execute: [{type: run, command: "touch ${PARENT_PATH}/${REF}.run"}]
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
	return kit.WaitForDetail(s.T(), client, ns, method+" "+outcome, readyIn, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.LastReturn != nil && d.LastReturn.Method == method && d.LastReturn.Outcome == outcome
	})
}

func (s *ExtensionsSuite) assertInside(
	env *kit.Env,
	parent string,
	name string,
) {
	root, err := paths.NamespacesAt(env.Home)
	s.Require().NoError(err)
	s.FileExists(filepath.Join(root, filepath.FromSlash(parent), name))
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

			row, status := client.Switch(stable, "beta", nil)

			s.Require().Equal(http.StatusAccepted, status)
			s.Equal(beta, row)
			s.waitRan(client, beta, domain.MethodUpdate, tc.outcome)
			s.NotContains(env.StateHistory(theme), string(domain.ArrowStateUninstalling))
			detail, _ := client.GetDetail(theme)
			s.Equal(beta, detail.Parent)
			s.assertInside(env, beta, "dark.theme")
			s.Equal(tc.runs, client.Execute(theme, "execute", nil))
			if tc.runs == http.StatusAccepted {
				s.waitRan(client, theme, domain.MethodExecute, "success")
				s.assertInside(env, beta, "v1.0.0.run")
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

	_, status := client.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	kit.WaitForDetail(s.T(), client, beta, "the new version", readyIn, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.ResolvedRef == "v2.0.0-beta.1" && d.State == string(domain.ArrowStateReady) && d.Parent == parent
	})
	s.Equal(http.StatusAccepted, client.Execute(beta, "execute", nil))
	s.waitRan(client, beta, domain.MethodExecute, "success")
	s.assertInside(env, parent, "v2.0.0-beta.1.run")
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
