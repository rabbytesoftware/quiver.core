//go:build integration && (darwin || linux)

package switching_test

import (
	"net/http"
	"path/filepath"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	namingKey = "quiver-test/naming"
	deepKey   = "quiver-test/deep"
	grownKey  = "quiver-test/grown"
	looseKey  = "quiver-test/loose"
)

func (s *SwitchingSuite) publishNeeds() {
	stable := kit.NSFor(editorKey, "stable")
	run := []string{method("install", "echo installed"), method("update", "echo updated")}
	s.publish(namingKey, manifestOf("naming", []string{stable}, run...))
	s.publish(deepKey, manifestOf("deep", []string{toolOf(namingKey)}, run...))
	s.publish(looseKey, manifestOf("loose", []string{string(domain.Namespace(stable).BareNamespace())}, run...))
	s.publish(grownKey, manifestOf("grown", nil, run...))
}

func (s *SwitchingSuite) grow() {
	storer, _ := s.Repos.Get(grownKey)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v1.1.0", []byte(manifestOf(
		"grown up", []string{kit.NSFor(editorKey, "stable")}, method("install", "echo installed"), method("update", "echo updated"),
	)))
}

func (s *SwitchingSuite) openedAmongOthers() *openedApp {
	s.publishNeeds()
	gate := filepath.Join(kit.Pipes(s.T(), "leave"), "leave")
	o := s.openedOver(gate, editor("nightly", "cat "+gate+" && echo nightly > version"))
	typed := o.env.TypedClient(s.T())
	s.Require().Equal(http.StatusCreated, typed.Add(kit.NSFor(deepKey, "v1.0.0")))
	s.Require().Equal(http.StatusCreated, typed.Add(kit.NSFor(looseKey, "v1.0.0")))
	s.Require().Equal(http.StatusCreated, typed.Add(kit.NSFor(editorKey, "v1.0.0")))
	s.install(o.env, o.quiver, kit.NSFor(grownKey, "stable"))
	s.grow()
	return o
}

func (s *SwitchingSuite) statusOfSwitch(
	quiver *client.Client,
	ns string,
	selector string,
) int {
	_, _, err := quiver.SwitchArrow(s.T().Context(), ns, selector, nil)
	refused := &client.APIError{}
	s.Require().ErrorAs(err, &refused)
	return refused.Status
}

func (s *SwitchingSuite) requireRefused(
	o *openedApp,
) {
	typed, nightly, pinned := o.env.TypedClient(s.T()), kit.NSFor(editorKey, "nightly"), kit.NSFor(editorKey, "v1.0.0")
	refusals := map[string]int{
		"an arrow that names the old version is added": typed.Add(kit.NSFor(namingKey, "v1.0.0")),
		"a dependency of a dependency names it":        typed.Install(kit.NSFor(deepKey, "v1.0.0"), nil),
		"an update of an installed arrow names it":     typed.Execute(kit.NSFor(grownKey, "stable"), "update", nil),
		"the new version is added":                     typed.Add(nightly),
		"another version goes to the new one":          s.statusOfSwitch(o.quiver, pinned, "nightly"),
		"it goes to a third version":                   s.statusOfSwitch(o.quiver, o.stable, "v1.0.0"),
		"it is uninstalled":                            typed.Uninstall(o.stable, nil),
		"it is removed":                                typed.Remove(o.stable),
		"its uninstall is asked for as a method":       typed.Execute(o.stable, "_uninstall", nil),
		"its install is asked for as a method":         typed.Execute(o.stable, "_install", nil),
	}
	for name, status := range refusals {
		s.Equal(http.StatusUnprocessableEntity, status, name)
	}
	s.Equal(http.StatusConflict, s.statusOfSwitch(o.quiver, pinned, "stable"), "another version goes to the old one")
}

func (s *SwitchingSuite) TestSwitch_WhileTheAppIsOpen_NothingComesInItsWay() {
	o := s.openedAmongOthers()

	s.requireRefused(o)
	s.wait(o.quiver, kit.Begin(s.T(), o.quiver, kit.NSFor(looseKey, "v1.0.0"), "install"), "done")
	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Stop(o.stable))

	s.ErrorContains(o.app.Wait(), "terminated")
	s.isSwitched(o)
	s.Equal(http.StatusCreated, o.env.TypedClient(s.T()).Add(kit.NSFor(namingKey, "v1.0.0")), "the name is free again")
}

func (s *SwitchingSuite) TestSwitch_WhileTheAppIsOpen_WhatAnUpdateOfAnotherArrowDroppedGoes() {
	s.publishTools()
	run := []string{method("install", "echo installed"), method("update", "echo updated")}
	s.publish(grownKey, manifestOf("grown", []string{toolOf(oldTool), toolOf(newTool)}, run...))
	gate := filepath.Join(kit.Pipes(s.T(), "leave"), "leave")
	grown := kit.NSFor(grownKey, "stable")
	o := s.openedOver(gate, needingTool(editor("nightly", "cat "+gate+" && echo nightly > version")))
	s.install(o.env, o.quiver, grown)
	storer, _ := s.Repos.Get(grownKey)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v1.1.0", []byte(manifestOf("grown up", nil, run...)))

	s.wait(o.quiver, kit.Begin(s.T(), o.quiver, grown, "update"), "done")

	s.requireStates(o.env, map[string]domain.ArrowState{
		toolOf(oldTool): domain.ArrowStateAbsent, toolOf(newTool): domain.ArrowStateReady, o.stable: domain.ArrowStateRunning,
	})
	s.waitsForTheApp(o)
	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Stop(o.stable))
	s.ErrorContains(o.app.Wait(), "terminated")
	s.isSwitched(o)
	s.requireStates(o.env, map[string]domain.ArrowState{toolOf(newTool): domain.ArrowStateReady})
}

func (s *SwitchingSuite) TestSwitch_WhileTheAppIsOpenAfterARestart_NothingComesInItsWay() {
	o := s.openedAmongOthers()
	o.env.CloseWithoutKilling()
	o.env = s.NewEnvWithHome(o.env.Home, kit.WithAppWatch(time.Hour))
	o.quiver = o.env.CLIClient(s.T())
	s.waitsForTheApp(o)

	s.requireRefused(o)

	s.Require().NoError(o.app.Process.Kill())
	s.ErrorContains(o.app.Wait(), "killed")
	s.isSwitched(o)
}
