//go:build integration

package extensions_test

import (
	"net/http"

	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *ExtensionsSuite) listed() (namespaces []string) {
	left, status := s.typed.List()
	s.Require().Equal(http.StatusOK, status)
	for _, arrow := range left {
		namespaces = append(namespaces, arrow.Namespace)
	}
	return namespaces
}

func (s *ExtensionsSuite) TestExtensions_OneThatWasOnlyAddedGoesWithTheLastVersionOfItsParent() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOns))
	pinned := kit.NSFor("quiver-test/ext-server", "v1.0.0")
	maps := s.publish("ext-maps", addOn("v1.0.0", "maps"))
	s.boot()
	for _, ns := range []string{server, pinned, maps} {
		s.add(ns)
	}

	s.Require().Equal(http.StatusOK, s.typed.Remove(server))
	s.Require().Equal(http.StatusOK, s.detailStatus(maps))
	s.Require().Equal(http.StatusOK, s.typed.Remove(pinned))

	s.Empty(s.listed())
}

func (s *ExtensionsSuite) detailStatus(
	ns string,
) int {
	_, status := s.typed.GetDetail(ns)
	return status
}
