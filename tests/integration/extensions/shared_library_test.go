//go:build integration

package extensions_test

import (
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *ExtensionsSuite) TestExtensions_ALibraryTheTargetNeedsThroughAnotherKeepsItsCommand() {
	r := s.appWithLibrary()
	framework := s.publish("ext-framework", toolManifest{needs: []string{r.library}}.text())
	s.release("ext-app", "v1.1.0", toolManifest{
		needs: []string{framework}, updateGate: r.gate,
		updateCheck: `test "$(` + s.tool(r.home) + `)" = library && `,
	}.text())

	s.Equal("failed", s.updateSaying(r, fail))
	s.checkKept(r)
	s.env.WaitForState(s.T(), framework, domain.ArrowStateAbsent, stateDeadline)

	s.Equal("done", s.updateSaying(r, goOn))
	s.finish(s.other(), "install")
	s.Equal(string(domain.ArrowStateReady), s.detail(r.library).State)
	s.Equal("library", s.toolSays(r.home))
}

func (s *ExtensionsSuite) TestExtensions_OnlyTheOneRowANameWithoutASelectorMeansIsDropped() {
	home := s.T().TempDir()
	byItself := s.publish("ext-library", toolManifest{}.text())
	byHand := kit.NSFor("quiver-test/ext-library", "v1.0.0")
	app := s.publish("ext-app", toolManifest{needs: []string{string(domain.Namespace(byItself).BareNamespace())}}.text())
	s.bootAt(home)
	s.add(app)
	s.finish(app, "install")
	s.add(byHand)
	s.finish(byHand, "install")
	s.release("ext-app", "v1.1.0", toolManifest{}.text())

	s.finish(app, "update")
	s.finish(s.other(), "install")

	s.Equal(string(domain.ArrowStateReady), s.detail(byHand).State)
	s.Equal(string(domain.ArrowStateReady), s.detail(byItself).State)
}

func (s *ExtensionsSuite) TestExtensions_TwoUpdatesThatDropTheSameLibraryGoOneAfterTheOther() {
	r := s.replaced(toolManifest{})
	second := s.publish("ext-second", toolManifest{needs: []string{r.library}}.text())
	s.add(second)
	s.finish(second, "install")
	s.release("ext-second", "v1.1.0", toolManifest{
		says: "second", updateCheck: `test "$(` + s.tool(r.home) + `)" = library && `,
	}.text())
	first := kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), r.app, domain.ArrowStateUpdating, stateDeadline)
	s.Equal(string(domain.ArrowStateReady), s.detail(r.library).State)
	then := kit.Begin(s.T(), s.quiver, second, "update")
	s.finish(s.other(), "install")

	s.Equal("queued", s.stageOf(then))
	s.answer(r.gate, fail)
	s.Equal("failed", s.endOf(first))
	s.Equal("done", s.endOf(then))

	s.checkKept(r)
}

func (s *ExtensionsSuite) TestExtensions_AnUpdateThatWaitsForAnotherThatDropsTheSameCanBeCancelled() {
	r := s.replaced(toolManifest{})
	second := s.publish("ext-second", toolManifest{needs: []string{r.library}}.text())
	s.add(second)
	s.finish(second, "install")
	s.release("ext-second", "v1.1.0", toolManifest{}.text())
	first := kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), r.app, domain.ArrowStateUpdating, stateDeadline)
	then := kit.Begin(s.T(), s.quiver, second, "update")
	s.finish(s.other(), "install")

	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(second, nil))
	s.env.WaitForState(s.T(), second, domain.ArrowStateAbsent, stateDeadline)

	s.Equal("cancelled", s.stageOf(then))
	s.answer(r.gate, goOn)
	s.Equal("done", s.endOf(first))
	s.checkReplaced(r, nothing)
}

func (s *ExtensionsSuite) TestExtensions_WhatAFailedUpdateFoundInstalledStays() {
	r := s.appWithLibrary()
	added := s.publish("ext-added", toolManifest{}.text())
	s.leaveBehind(added)
	s.release("ext-app", "v1.1.0", toolManifest{needs: []string{added}, updateGate: r.gate}.text())

	s.Equal("failed", s.updateSaying(r, fail))
	s.finish(s.other(), "install")

	s.checkKept(r)
	s.Equal(string(domain.ArrowStateReady), s.detail(added).State)
}
