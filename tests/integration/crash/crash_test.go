//go:build integration

package crash_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func TestMain(m *testing.M) { kit.Main(m) }

type CrashSuite struct{ kit.IntegrationSuite }

func TestCrashIntegration(t *testing.T) {
	suite.Run(t, new(CrashSuite))
}

const wait = 120 * time.Second

func (s *CrashSuite) repo(
	key string,
	manifest []byte,
) *memory.Storage {
	storer := kit.BuildUpgradeRepo(s.T(), manifest)
	s.Repos.Set(key, storer)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	return storer
}

func (s *CrashSuite) ready(
	home string,
	ns string,
) (*kit.Env, *kit.TypedClient) {
	env := s.NewEnvWithHome(home)
	tc := env.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc.Add(ns))
	env.WaitForListLen(s.T(), 1, wait)
	s.Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, wait)
	return env, tc
}

func (s *CrashSuite) TestCrash_MidInstall_Recovery() {
	home, held := s.T().TempDir(), kit.NewHeldStep(s.T())
	ns := kit.NSFor("quiver-test/tool-a-slow", "v1")
	before := s.NewEnvWithHome(home)
	tc := before.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc.Add(ns))
	before.WaitForListLen(s.T(), 1, wait)

	s.Equal(http.StatusAccepted, tc.Install(ns, held.Vars()))
	held.WaitBegun(s.T())
	before.CloseCrashing()

	after := s.NewEnvWithHome(home)
	after.WaitForState(s.T(), ns, domain.ArrowStateAbsent, wait)
	after.Close()
}

func (s *CrashSuite) TestCrash_MidUninstall_Recovery() {
	home, held := s.T().TempDir(), kit.NewHeldStep(s.T())
	ns := kit.NSFor("quiver-test/tool-a-slow", "v1")
	before, tc := s.ready(home, ns)

	s.Equal(http.StatusAccepted, tc.Uninstall(ns, held.Vars()))
	held.WaitBegun(s.T())
	before.CloseCrashing()

	after := s.NewEnvWithHome(home)
	after.WaitForState(s.T(), ns, domain.ArrowStateAbsent, wait)
	after.Close()
}

func (s *CrashSuite) TestCrash_MidUpdate_Recovery() {
	const key = "quiver-test/tool-with-update-crash"
	home, held := s.T().TempDir(), kit.NewHeldStep(s.T())
	storer := s.repo(key, kit.ReadFixture(s.T(), "tool-with-update/arrow.yaml"))
	ns := kit.NSFor(key, "v1")
	before, tc := s.ready(home, ns)
	var moved string
	s.Repos.Mutate(func() { moved = kit.MoveTagToNewCommit(s.T(), storer, "v1") })

	s.Equal(http.StatusAccepted, tc.Execute(ns, "_update", held.Vars()))
	held.WaitBegun(s.T())
	before.CloseCrashing()

	after := s.NewEnvWithHome(home)
	again := after.TypedClient(s.T())
	after.WaitForState(s.T(), ns, domain.ArrowStateAbsent, wait)
	s.Equal(http.StatusAccepted, again.Install(ns, nil))
	kit.WaitForDetail(s.T(), again, ns, "the reinstalled row installed the moved commit", wait, installedAt(moved))
	after.Close()
}

func installedAt(
	commit string,
) func(
	d dto.ArrowDetailDTO,
	status int,
) bool {
	return func(
		d dto.ArrowDetailDTO,
		status int,
	) bool {
		return status == http.StatusOK &&
			d.InstalledCommit == commit &&
			d.Available == nil &&
			d.State == string(domain.ArrowStateReady)
	}
}

func (s *CrashSuite) TestCrash_Running_AlivePID_Recovery() {
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(kit.NSFor("quiver-test/service-running", "v1")))
	env1.WaitForListLen(s.T(), 1, wait)
	s.Equal(http.StatusAccepted, tc1.Install(kit.NSFor("quiver-test/service-running", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateReady, wait)
	s.Equal(http.StatusAccepted, tc1.Execute(kit.NSFor("quiver-test/service-running", "v1"), "start", nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateRunning, wait)
	env1.WaitForActivePID(s.T(), kit.NSFor("quiver-test/service-running", "v1"), wait)
	env1.CloseWithoutKilling()

	env2 := s.NewEnvWithHome(home)
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateDetached, wait)
	env2.Close()
}

func (s *CrashSuite) TestCrash_Detached_StopTerminatesProcess() {
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(kit.NSFor("quiver-test/service-running", "v1")))
	env1.WaitForListLen(s.T(), 1, wait)
	s.Equal(http.StatusAccepted, tc1.Install(kit.NSFor("quiver-test/service-running", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateReady, wait)
	s.Equal(http.StatusAccepted, tc1.Execute(kit.NSFor("quiver-test/service-running", "v1"), "start", nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateRunning, wait)
	env1.WaitForActivePID(s.T(), kit.NSFor("quiver-test/service-running", "v1"), wait)
	env1.CloseWithoutKilling()

	env2 := s.NewEnvWithHome(home)
	tc2 := env2.TypedClient(s.T())
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateDetached, wait)

	s.Equal(http.StatusAccepted, tc2.Stop(kit.NSFor("quiver-test/service-running", "v1")))
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateReady, wait)
	env2.Close()
}

func (s *CrashSuite) TestCrash_SIGTERMDuringInstall() {
	home, held := s.T().TempDir(), kit.NewHeldStep(s.T())
	ns := kit.NSFor("quiver-test/tool-a-slow", "v1")
	before := s.NewEnvWithHome(home)
	tc := before.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc.Add(ns))
	before.WaitForArrow(s.T(), ns, wait)

	s.Equal(http.StatusAccepted, tc.Install(ns, held.Vars()))
	held.WaitBegun(s.T())
	before.Close()

	after := s.NewEnvWithHome(home)
	detail, status := after.TypedClient(s.T()).GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.Equal(string(domain.ArrowStateAbsent), detail.State)
	after.Close()
}

func (s *CrashSuite) TestCrash_MidStop_Recovery() {
	const key = "quiver-test/service-stopping-slow-crash"
	home, held := s.T().TempDir(), kit.NewHeldStep(s.T())
	s.repo(key, held.In(kit.ReadFixture(s.T(), "service-stopping-slow/arrow.yaml")))
	ns := kit.NSFor(key, "v1")
	before, tc := s.ready(home, ns)
	s.Equal(http.StatusAccepted, tc.Execute(ns, "execute", nil))
	before.WaitForState(s.T(), ns, domain.ArrowStateRunning, wait)

	s.Equal(http.StatusAccepted, tc.Stop(ns))
	held.WaitBegun(s.T())
	before.CloseCrashing()

	after := s.NewEnvWithHome(home)
	after.WaitForState(s.T(), ns, domain.ArrowStateReady, wait)
	after.Close()
}
