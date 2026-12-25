//go:build integration

package extensions_test

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *ExtensionsSuite) appWithBareLibrary() (r replacement, newer string) {
	r.home, r.gate = s.T().TempDir(), s.gate()
	r.library = s.publish("ext-library", toolManifest{says: "library"}.text())
	r.app = s.publish("ext-app", toolManifest{needs: []string{string(domain.Namespace(r.library).BareNamespace())}}.text())
	s.bootAt(r.home)
	s.add(r.app)
	s.finish(r.app, "install")
	s.Require().Equal("library", s.toolSays(r.home))
	newer = kit.NSFor("quiver-test/ext-library", "v2.*")
	s.release("ext-library", "v2.0.0", toolManifest{says: "newer"}.text())
	s.release("ext-app", "v1.1.0", toolManifest{needs: []string{newer}, updateGate: r.gate}.text())
	return r, newer
}

func (s *ExtensionsSuite) TestExtensions_ALibraryWithoutASelectorGivesWayToOneWithASelector() {
	r, newer := s.appWithBareLibrary()

	s.Equal("failed", s.updateSaying(r, fail))
	s.checkKept(r)
	s.env.WaitForState(s.T(), newer, domain.ArrowStateAbsent, stateDeadline)

	s.Equal("done", s.updateSaying(r, goOn))
	s.checkReplaced(r, "newer")
	s.Equal(string(domain.ArrowStateReady), s.detail(newer).State)
}

func (s *ExtensionsSuite) TestExtensions_CoreStopsWhileALibraryWithoutASelectorIsReplaced() {
	r, newer := s.appWithBareLibrary()
	kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), r.app, domain.ArrowStateUpdating, stateDeadline)
	s.Equal("newer", s.toolSays(r.home))

	s.crash(r.home)
	s.env.WaitForState(s.T(), newer, domain.ArrowStateAbsent, stateDeadline)

	s.checkKept(r)
	s.Equal("done", s.updateSaying(r, goOn))
	s.checkReplaced(r, "newer")
}

func (s *ExtensionsSuite) TestExtensions_ANameThatLosesItsSelectorKeepsTheLibrary() {
	r := s.appWithLibrary()
	s.release("ext-app", "v1.1.0", toolManifest{needs: []string{string(domain.Namespace(r.library).BareNamespace())}, updateGate: r.gate}.text())

	s.Equal("failed", s.updateSaying(r, fail))
	s.checkKept(r)
	s.Equal("done", s.updateSaying(r, goOn))
	s.finish(s.other(), "install")

	s.Equal("v1.1.0", s.detail(r.app).ResolvedRef)
	s.Equal(string(domain.ArrowStateReady), s.detail(r.library).State)
	s.Equal("library", s.toolSays(r.home))
}

func (s *ExtensionsSuite) TestExtensions_WhoNamesALibraryWithoutASelectorKeepsTheOneItHas() {
	r, newer := s.appWithBareLibrary()
	another := s.publish("ext-another", toolManifest{needs: []string{string(domain.Namespace(r.library).BareNamespace())}}.text())
	s.add(another)
	s.finish(another, "install")

	s.Equal("failed", s.updateSaying(r, fail))
	s.checkKept(r)
	s.env.WaitForState(s.T(), newer, domain.ArrowStateAbsent, stateDeadline)
	s.Equal("library", s.toolSays(r.home))

	s.Equal("done", s.updateSaying(r, goOn))
	s.finish(s.other(), "install")
	s.NotContains(s.env.StateHistory(r.library), string(domain.ArrowStateUninstalling))
	s.Equal(string(domain.ArrowStateReady), s.detail(newer).State)
}

func (s *ExtensionsSuite) TestExtensions_ALibraryAnUpdateBringsBesideAnotherVersionStays() {
	pinned := kit.NSFor("quiver-test/ext-library", "v1.0.0")
	brought := s.publish("ext-library", toolManifest{}.text())
	another := s.publish("ext-another", toolManifest{needs: []string{pinned}}.text())
	app := s.publish("ext-app", toolManifest{}.text())
	s.bootAt(s.T().TempDir())
	for _, ns := range []string{another, app} {
		s.add(ns)
		s.finish(ns, "install")
	}
	s.release("ext-app", "v1.1.0", toolManifest{needs: []string{string(domain.Namespace(brought).BareNamespace())}}.text())

	s.finish(app, "update")
	s.finish(s.other(), "install")

	s.Equal(string(domain.ArrowStateReady), s.detail(brought).State)
	s.Equal(string(domain.ArrowStateReady), s.detail(pinned).State)
}

func (s *ExtensionsSuite) TestExtensions_AFailedUpdateGivesACommandBackToTheVersionThatHadItLast() {
	r, newer := s.appWithBareLibrary()
	another := s.publish("ext-another", toolManifest{needs: []string{string(domain.Namespace(r.library).BareNamespace())}}.text())
	s.add(another)
	s.finish(another, "install")
	s.Equal("done", s.updateSaying(r, goOn))
	s.Require().Equal("newer", s.toolSays(r.home))
	newest := kit.NSFor("quiver-test/ext-library", "v3.*")
	s.release("ext-library", "v3.0.0", toolManifest{says: "newest"}.text())
	s.release("ext-app", "v1.2.0", toolManifest{needs: []string{newest}, updateGate: r.gate}.text())

	s.Equal("failed", s.updateSaying(r, fail))
	s.env.WaitForState(s.T(), newest, domain.ArrowStateAbsent, stateDeadline)

	s.Equal("newer", s.toolSays(r.home))
	s.NotContains(s.env.StateHistory(newer), string(domain.ArrowStateUninstalling))
}

func (s *ExtensionsSuite) appThatWentBackToAnOlderLibrary() (r replacement) {
	r.home, r.gate = s.T().TempDir(), s.gate()
	s.publish("ext-library", toolManifest{says: "library"}.text())
	s.release("ext-library", "v2.0.0", toolManifest{says: "newer"}.text())
	r.library = kit.NSFor("quiver-test/ext-library", "v1.*")
	newer := kit.NSFor("quiver-test/ext-library", "v2.*")
	r.app = s.publish("ext-app", toolManifest{}.text())
	s.bootAt(r.home)
	for _, ns := range []string{newer, r.app} {
		s.add(ns)
		s.finish(ns, "install")
	}
	s.Require().Equal("newer", s.toolSays(r.home))
	s.release("ext-app", "v1.1.0", toolManifest{needs: []string{r.library}}.text())
	s.finish(r.app, "update")
	s.Require().Equal("library", s.toolSays(r.home))
	s.release("ext-app", "v1.2.0", toolManifest{needs: []string{newer}, updateGate: r.gate}.text())
	return r
}

func (s *ExtensionsSuite) TestExtensions_AFailedUpdateToAnInstalledLibraryLeavesTheCommandWhereItWas() {
	r := s.appThatWentBackToAnOlderLibrary()

	s.Equal("failed", s.updateSaying(r, fail))

	s.Equal("library", s.toolSays(r.home))
	s.Equal("v1.1.0", s.detail(r.app).ResolvedRef)
	s.Equal("done", s.updateSaying(r, goOn))
	s.env.WaitForState(s.T(), r.library, domain.ArrowStateAbsent, stateDeadline)
	s.Equal("newer", s.toolSays(r.home))
}

func (s *ExtensionsSuite) TestExtensions_CoreStopsWhileAnAppMovesToAnInstalledLibrary() {
	r := s.appThatWentBackToAnOlderLibrary()
	kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), r.app, domain.ArrowStateUpdating, stateDeadline)
	s.Equal("newer", s.toolSays(r.home))

	s.crash(r.home)
	s.finish(s.other(), "install")

	s.Equal("library", s.toolSays(r.home))
	s.Equal("v1.1.0", s.detail(r.app).ResolvedRef)
}
