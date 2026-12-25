//go:build integration

package extensions_test

import (
	"net/http"
	"os"
	"path/filepath"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type heldUpdate struct {
	gate   string
	job    string
	server string
	maps   string
	skins  string
	other  string
}

func (s *ExtensionsSuite) holdUpdateOfParent(
	home string,
) (held heldUpdate) {
	held.gate = filepath.Join(s.T().TempDir(), "gate")
	s.Require().NoError(syscall.Mkfifo(held.gate, 0o600))
	held.server = s.publish("ext-server", parent("v1.0.0", takingAddOns))
	held.maps = s.publish("ext-maps", addOn("v1.0.0", "maps"))
	held.skins = s.publish("ext-skins", addOn("v1.0.0", "skins"))
	held.other = s.publish("ext-other", libraryOffering("v1.0.0", "mark"))
	s.bootAt(home)
	for _, ns := range []string{held.server, held.maps, held.skins, held.other} {
		s.add(ns)
	}
	s.finish(held.server, "install")
	s.finish(held.skins, "install")
	s.release("ext-server", "v1.1.0", parentUpdatingOnce("v1.1.0", held.gate))
	s.release("ext-skins", "v1.1.0", addOn("v1.1.0", "skins"))
	held.job = kit.Begin(s.T(), s.quiver, held.server, "update")
	s.env.WaitForState(s.T(), held.server, domain.ArrowStateUpdating, stateDeadline)
	return held
}

func (h heldUpdate) letGo() error {
	return os.WriteFile(h.gate, []byte("go on"), 0o600)
}

func (s *ExtensionsSuite) bootAt(
	home string,
) {
	s.env = s.NewEnvWithHome(home)
	s.typed, s.quiver = s.env.TypedClient(s.T()), s.env.CLIClient(s.T())
}

func (s *ExtensionsSuite) stageOf(
	jobID string,
) string {
	queue, err := s.quiver.Downloads(s.T().Context())
	s.Require().NoError(err)
	for _, job := range queue.Jobs {
		if job.ID == jobID {
			return job.Stage
		}
	}
	return ""
}

func (s *ExtensionsSuite) TestExtensions_WhoWaitsForAnUpdateOfTheParentHoldsNobodyElse() {
	held := s.holdUpdateOfParent(s.T().TempDir())
	maps := kit.Begin(s.T(), s.quiver, held.maps, "install")
	skins := kit.Begin(s.T(), s.quiver, held.skins, "update")

	s.finish(held.other, "install")
	s.Equal([]string{"queued", "queued"}, []string{s.stageOf(maps), s.stageOf(skins)})
	refused := s.refusalOf(s.env.Client(s.T()).Uninstall(held.server, nil))
	s.Equal("state_violation", refused.Code)

	s.Require().NoError(held.letGo())

	for _, job := range []string{held.job, maps, skins} {
		s.Equal("done", kit.WaitForJob(s.T(), s.quiver, job, kit.Finished).Stage)
	}
	s.Equal("v1.1.0", s.detail(held.server).ResolvedRef)
	s.Equal("v1.1.0", s.detail(held.skins).ResolvedRef)
	s.Equal(held.server, s.detail(held.maps).Parent)
}

func (s *ExtensionsSuite) TestExtensions_WhoWaitsForAnUpdateOfTheParentCanBeCancelled() {
	held := s.holdUpdateOfParent(s.T().TempDir())
	waiting := []string{
		kit.Begin(s.T(), s.quiver, held.maps, "install"),
		kit.Begin(s.T(), s.quiver, held.skins, "update"),
	}

	for _, job := range waiting {
		s.Require().NoError(s.quiver.CancelDownload(s.T().Context(), job))
	}
	s.Require().NoError(held.letGo())

	s.Equal("done", kit.WaitForJob(s.T(), s.quiver, held.job, kit.Finished).Stage)
	s.Equal([]string{"cancelled", "cancelled"}, []string{s.stageOf(waiting[0]), s.stageOf(waiting[1])})
	s.Equal(string(domain.ArrowStateAbsent), s.detail(held.maps).State)
	s.Equal("v1.0.0", s.detail(held.skins).ResolvedRef)
}

func (s *ExtensionsSuite) TestExtensions_WhoWaitsForAnUpdateOfTheParentGoesOnAfterARestart() {
	home := s.T().TempDir()
	held := s.holdUpdateOfParent(home)
	maps := kit.Begin(s.T(), s.quiver, held.maps, "install")
	skins := kit.Begin(s.T(), s.quiver, held.skins, "update")

	s.env.CloseCrashing()
	s.bootAt(home)

	s.Equal("interrupted", kit.WaitForJob(s.T(), s.quiver, held.job, kit.Finished).Failure.Code)
	for _, job := range []string{maps, skins} {
		s.Equal("done", kit.WaitForJob(s.T(), s.quiver, job, kit.Finished).Stage)
	}
	s.Equal("v1.0.0", s.detail(held.server).ResolvedRef)
	s.Equal(held.server, s.detail(held.maps).Parent)
}

func (s *ExtensionsSuite) adopt(
	ns string,
	ref string,
) {
	response := s.env.Client(s.T()).Adopt(ns, ref)
	defer func() { s.NoError(response.Body.Close()) }()
	s.Require().Less(response.StatusCode, http.StatusBadRequest)
	s.Equal(ref, s.detail(ns).ResolvedRef)
}

func (s *ExtensionsSuite) TestExtensions_AnAdoptedVersionIsRecordedWhateverItsExtensionsFit() {
	server := s.publish("ext-server", parent("v1.0.0", takingRunningAddOns))
	bridge := s.publish("ext-bridge", runningAddOn())
	s.boot()
	for _, ns := range []string{server, bridge} {
		s.add(ns)
		s.finish(ns, "install")
	}
	s.release("ext-server", "v1.1.0", parent("v1.1.0", takingRunningAddOns))
	s.release("ext-server", "v1.2.0", parent("v1.2.0", takingAddOns))
	s.release("ext-server", "v1.3.0", parent("v1.3.0", takingAddOns))

	s.adopt(server, "v1.1.0")
	s.Require().Equal(http.StatusAccepted, s.typed.Execute(bridge, "execute", nil))
	s.env.WaitForState(s.T(), bridge, domain.ArrowStateRunning, stateDeadline)

	s.adopt(server, "v1.2.0")
	s.Require().Equal(http.StatusAccepted, s.typed.Stop(bridge))
	s.env.WaitForState(s.T(), bridge, domain.ArrowStateReady, stateDeadline)
	refused := s.refusalOf(s.env.Client(s.T()).Execute(bridge, "execute", nil))
	s.Equal("extension_not_accepted", refused.Code)

	s.typed.CheckAvailable(server)
	_, ahead := s.resolved(server)
	s.Equal("v1.3.0", ahead)
	s.finish(server, "update")
	s.Equal("v1.3.0", s.detail(server).ResolvedRef)

	s.release("ext-bridge", "v1.1.0", addOn("v1.1.0", "bridge"))
	s.finish(bridge, "update")
	s.Equal("v1.1.0", s.detail(bridge).ResolvedRef)
	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(bridge, nil))
	s.env.WaitForState(s.T(), bridge, domain.ArrowStateAbsent, stateDeadline)
}
