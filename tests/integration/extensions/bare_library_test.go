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
