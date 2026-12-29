//go:build integration

package crash_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func TestMain(m *testing.M) { kit.Main(m) }

const updatingKey = "quiver-test/tool-with-update-crash"

type DaemonSuite struct{ kit.IntegrationSuite }

func TestDaemon(
	t *testing.T,
) {
	suite.Run(t, new(DaemonSuite))
}

func (s *DaemonSuite) TestServes() {
	storer := kit.BuildUpgradeRepo(s.T(), kit.ReadFixture(s.T(), "tool-with-update/arrow.yaml"))
	kit.MoveTagToNewCommit(s.T(), storer, "v1")
	s.Repos.Set(updatingKey, storer)
	kit.ServeKillable(&s.IntegrationSuite)
}

type CrashSuite struct{ kit.IntegrationSuite }

func TestCrashIntegration(t *testing.T) {
	suite.Run(t, new(CrashSuite))
}

// TestCrash_MidInstall_Recovery: crash while tool-a-slow is installing.
// tool-a-slow has a 1s sleep in its install step, giving us time to close.
// Expected recovery: absent (install never completed).
func (s *CrashSuite) TestCrash_MidInstall_Recovery() {
	home := s.T().TempDir()

	env1 := kit.StartKillable(s.T(), "^TestDaemon$", home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(kit.NSFor("quiver-test/tool-a-slow", "v1")))
	s.Equal(http.StatusAccepted, tc1.Install(kit.NSFor("quiver-test/tool-a-slow", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/tool-a-slow", "v1"), domain.ArrowStateInstalling, 120*time.Second)
	env1.Kill()

	env2 := s.NewEnvWithHome(home)
	// WaitForState waits for the runtime.recovered WS event — ensuring recovery used
	// RecoverInterrupted (not Forget). If Forget were called the runtime would be gone
	// and no WS event would arrive, causing a timeout here.
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/tool-a-slow", "v1"), domain.ArrowStateAbsent, 120*time.Second)
	env2.Close()
}

// TestCrash_MidUninstall_Recovery: crash while tool-a-slow is uninstalling.
// tool-a-slow has a 1s sleep in its uninstall step.
// Expected recovery: absent (partial uninstall = treat as not installed).
func (s *CrashSuite) TestCrash_MidUninstall_Recovery() {
	home := s.T().TempDir()

	env1 := kit.StartKillable(s.T(), "^TestDaemon$", home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(kit.NSFor("quiver-test/tool-a-slow", "v1")))
	s.Equal(http.StatusAccepted, tc1.Install(kit.NSFor("quiver-test/tool-a-slow", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/tool-a-slow", "v1"), domain.ArrowStateReady, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Uninstall(kit.NSFor("quiver-test/tool-a-slow", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/tool-a-slow", "v1"), domain.ArrowStateUninstalling, 120*time.Second)
	env1.Kill()

	env2 := s.NewEnvWithHome(home)
	// WaitForState waits for the runtime.recovered WS event — ensuring recovery used
	// RecoverInterrupted (not Forget). If Forget were called the runtime would be gone
	// and no WS event would arrive, causing a timeout here.
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/tool-a-slow", "v1"), domain.ArrowStateAbsent, 120*time.Second)
	env2.Close()
}

// TestCrash_MidUpdate_Recovery: crash while tool-with-update is updating.
// tool-with-update has a 1s sleep in its update step. An update only runs when
// something is ahead of the row, so the fixture's tag is force-moved first.
// Expected recovery: absent (partial update = unsafe; needs reinstall), and the
// update target the crashed daemon held in memory must not wedge the row: once
// reinstalled, it installs the moved commit.
func (s *CrashSuite) TestCrash_MidUpdate_Recovery() {
	storer := kit.BuildUpgradeRepo(s.T(), kit.ReadFixture(s.T(), "tool-with-update/arrow.yaml"))
	s.Repos.Set(updatingKey, storer)
	s.T().Cleanup(func() { s.Repos.Delete(updatingKey) })
	ns := kit.NSFor(updatingKey, "v1")
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(ns))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)

	env1.Close()

	daemon := kit.StartKillable(s.T(), "^TestDaemon$", home)
	s.Equal(http.StatusAccepted, daemon.TypedClient(s.T()).Execute(ns, "_update", nil))
	daemon.WaitForState(s.T(), ns, domain.ArrowStateUpdating, 120*time.Second)
	daemon.Kill()

	var moved string
	s.Repos.Mutate(func() { moved = kit.MoveTagToNewCommit(s.T(), storer, "v1") })
	env2 := s.NewEnvWithHome(home)
	tc2 := env2.TypedClient(s.T())
	// WaitForState waits for the runtime.recovered WS event — ensuring recovery used
	// RecoverInterrupted (not Forget). If Forget were called the runtime would be gone
	// and no WS event would arrive, causing a timeout here.
	env2.WaitForState(s.T(), ns, domain.ArrowStateAbsent, 120*time.Second)

	// The crashed update stamped nothing, so the row still names the moved
	// commit as ahead of it; with nothing installed, the install lands it.
	s.Equal(http.StatusAccepted, tc2.Install(ns, nil))
	kit.WaitForDetail(s.T(), tc2, ns, "the reinstalled row installed the moved commit", 120*time.Second,
		func(d dto.ArrowDetailDTO, status int) bool {
			return status == http.StatusOK &&
				d.InstalledCommit == moved &&
				d.Available == nil &&
				d.State == string(domain.ArrowStateReady)
		},
	)
	env2.Close()
}

// TestCrash_SIGTERMDuringInstall: graceful shutdown (SIGTERM equivalent) while
// tool-a-slow is mid-install. env.Close() calls appContainer.Shutdown which
// drains via drainWg. Arrow must NOT be stuck in installing on restart.
func (s *CrashSuite) TestCrash_SIGTERMDuringInstall() {
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-a-slow", "v1")
	s.Equal(http.StatusCreated, tc1.Add(ns))
	env1.WaitForArrow(s.T(), ns, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateInstalling, 120*time.Second)
	env1.Close() // graceful shutdown — drainWg waits for install to finish or abort

	env2 := s.NewEnvWithHome(home)
	detail, status := env2.TypedClient(s.T()).GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.NotEqual(string(domain.ArrowStateInstalling), detail.State,
		"arrow must not be stuck in installing after graceful shutdown, got: %s", detail.State)
	env2.Close()
}
