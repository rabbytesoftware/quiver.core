//go:build integration

package extensions_test

import (
	"bytes"
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type switchedFamily struct {
	server string
	maps   string
}

func (s *ExtensionsSuite) installedFamily(
	home string,
) (family switchedFamily) {
	family.server = s.publish("ext-server", parent("v1.0.0", takingAddOns))
	family.maps = s.publish("ext-maps", addOn("v1.0.0", "maps"))
	s.bootAt(home)
	for _, ns := range []string{family.server, family.maps} {
		s.add(ns)
		s.finish(ns, "install")
	}
	return family
}

func (s *ExtensionsSuite) switched(
	name string,
	from string,
	selector string,
) (to string) {
	s.Equal("done", s.endOf(s.beginSwitch(from, selector)))
	return kit.NSFor("quiver-test/"+name, selector)
}

func (s *ExtensionsSuite) beginSwitch(
	ns string,
	selector string,
) (job string) {
	job, queued, err := s.quiver.SwitchArrow(s.T().Context(), ns, selector, nil)
	s.Require().NoError(err)
	s.Require().True(queued)
	return job
}

func (s *ExtensionsSuite) codeOfSwitch(
	ns string,
	selector string,
) string {
	_, _, err := s.quiver.SwitchArrow(s.T().Context(), ns, selector, nil)
	refused := &client.APIError{}
	s.Require().ErrorAs(err, &refused)
	return refused.Code
}

func (s *ExtensionsSuite) checkUninstallTakes(
	server string,
	maps string,
) {
	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(server, nil))
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)
	s.Equal(string(domain.ArrowStateAbsent), s.detail(maps).State)
}

func (s *ExtensionsSuite) TestExtensions_FollowAParentThatIsSwitched() {
	home := s.T().TempDir()
	family := s.installedFamily(home)

	server := s.switched("ext-server", family.server, "v1.*")

	s.Equal(server, s.detail(family.maps).Parent)
	s.crash(home)
	s.Equal(server, s.detail(family.maps).Parent)
	s.release("ext-server", "v1.1.0", parent("v1.1.0", takingAddOns))
	s.finish(server, "update")
	s.checkUninstallTakes(server, family.maps)
}

func (s *ExtensionsSuite) TestExtensions_OneThatIsSwitchedStaysWithItsParent() {
	family := s.installedFamily(s.T().TempDir())

	maps := s.switched("ext-maps", family.maps, "v1.*")

	s.Equal(family.server, s.detail(maps).Parent)
	s.checkUninstallTakes(family.server, maps)
}

func (s *ExtensionsSuite) TestExtensions_FollowAParentNothingIsInstalledFrom() {
	family := switchedFamily{
		server: s.publish("ext-server", parent("v1.0.0", takingAddOns)),
		maps:   s.publish("ext-maps", addOn("v1.0.0", "maps")),
	}
	s.boot()
	s.add(family.server)
	s.finish(family.server, "install")
	s.add(family.maps)
	s.finish(family.maps, "install")
	s.checkUninstallTakes(family.server, family.maps)

	_, queued, err := s.quiver.SwitchArrow(s.T().Context(), family.server, "v1.*", nil)
	s.Require().NoError(err)
	s.False(queued)

	server := kit.NSFor("quiver-test/ext-server", "v1.*")
	s.finish(server, "install")
	s.finish(family.maps, "install")
	s.Equal(server, s.detail(family.maps).Parent)
}

func (s *ExtensionsSuite) TestExtensions_AVersionThatDoesNotFitTheFamilyIsRefused() {
	family := s.installedFamily(s.T().TempDir())
	s.release("ext-server", "v2.0.0", parent("v2.0.0", takingOtherAddOns))
	s.release("ext-maps", "v2.0.0", bytes.ReplaceAll(addOn("v2.0.0", "maps"), []byte("touch "), []byte("cp /dev/null ")))

	s.Equal("extension_not_accepted", s.codeOfSwitch(family.server, "v2.*"))
	s.Equal("extension_not_accepted", s.codeOfSwitch(family.maps, "v2.*"))

	s.Equal("v1.0.0", s.detail(family.server).ResolvedRef)
	s.Equal("v1.0.0", s.detail(family.maps).ResolvedRef)
	s.Equal(family.server, s.detail(family.maps).Parent)
}

func (s *ExtensionsSuite) TestExtensions_WaitWhileTheirParentIsSwitched() {
	family, gate := s.installedFamily(s.T().TempDir()), s.gate()
	skins := s.publish("ext-skins", addOn("v1.0.0", "skins"))
	s.add(skins)
	s.release("ext-server", "v1.1.0", parentUpdatingOnce("v1.1.0", gate))
	switching := s.beginSwitch(family.server, "v1.1.0")
	s.env.WaitForState(s.T(), family.server, domain.ArrowStateUpdating, stateDeadline)

	installing := kit.Begin(s.T(), s.quiver, skins, "install")
	s.Equal("queued", s.stageOf(installing))
	s.Equal("state_violation", s.refusalOf(s.env.Client(s.T()).Uninstall(family.server, nil)).Code)
	s.answer(gate, "go on")

	s.Equal("done", s.endOf(switching))
	s.Equal("done", s.endOf(installing))
	server := kit.NSFor("quiver-test/ext-server", "v1.1.0")
	s.Equal(server, s.detail(skins).Parent)
	s.Equal(server, s.detail(family.maps).Parent)
}
