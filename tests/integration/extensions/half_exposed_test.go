//go:build integration

package extensions_test

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *ExtensionsSuite) TestExtensions_ALibraryThatExposesOnlyHalfGivesTheCommandBackAfterAFailure() {
	newer := kit.NSFor("quiver-test/ext-library", "v2.*")
	r := s.replaced(toolManifest{needs: []string{newer}})
	s.release("ext-library", "v2.0.0", toolManifest{says: "newer", alsoExposes: "x"}.text())

	s.Equal("failed", s.updateSaying(r, fail))
	s.checkKept(r)
	s.env.WaitForState(s.T(), newer, domain.ArrowStateAbsent, stateDeadline)

	s.Equal("done", s.updateSaying(r, goOn))
	s.checkReplaced(r, "newer")
}

func (s *ExtensionsSuite) TestExtensions_AnOlderLibraryWhoseInstallFailsHalfWayLeavesTheCommandToTheNewerOne() {
	r := replacement{home: s.T().TempDir(), gate: s.gate()}
	s.publish("ext-library", toolManifest{says: "library", installGate: r.gate}.text())
	s.release("ext-library", "v2.0.0", toolManifest{says: "newer"}.text())
	older, newer := kit.NSFor("quiver-test/ext-library", "v1.*"), kit.NSFor("quiver-test/ext-library", "v2.*")
	r.app = s.publish("ext-app", toolManifest{}.text())
	s.bootAt(r.home)
	for _, ns := range []string{newer, r.app} {
		s.add(ns)
		s.finish(ns, "install")
	}
	s.release("ext-app", "v1.1.0", toolManifest{needs: []string{older}}.text())

	s.Equal("failed", s.updateSaying(r, fail))

	s.Equal("newer", s.toolSays(r.home))
	s.Equal("v1.0.0", s.detail(r.app).ResolvedRef)
	s.Equal(string(domain.ArrowStateAbsent), s.detail(older).State)
	s.Equal("done", s.updateSaying(r, goOn))
	s.Equal("library", s.toolSays(r.home))
}
