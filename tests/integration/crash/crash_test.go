//go:build integration

package crash_test

import (
	"net/http"
	"strings"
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

const staysLong = `variables:
  - name: SECONDS
    type: string
    default: "3600"
targets:`

func (s *CrashSuite) repoWhereItStays(
	fixture string,
	step string,
) (ns string, storer *memory.Storage) {
	content := string(kit.ReadFixture(s.T(), fixture+"/arrow.yaml"))
	s.Require().Contains(content, step)
	content = strings.NewReplacer(
		step, "sleep ${SECONDS}",
		"timeout: 10s", "timeout: 3700s",
		"targets:", staysLong,
	).Replace(content)
	key := "quiver-test/" + fixture + "-crash"
	storer = kit.BuildUpgradeRepo(s.T(), []byte(content))
	s.Repos.Set(key, storer)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	return kit.NSFor(key, "v1"), storer
}

func (s *CrashSuite) TestCrash_MidInstall_Recovery() {
	ns, _ := s.repoWhereItStays("tool-a-slow", "sleep 1 && echo installed-tool-a-slow")
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(ns))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateInstalling, 120*time.Second)
	env1.CloseCrashing()

	env2 := s.NewEnvWithHome(home)
	env2.WaitForState(s.T(), ns, domain.ArrowStateAbsent, 120*time.Second)
	env2.Close()
}

func (s *CrashSuite) TestCrash_MidUninstall_Recovery() {
	ns, _ := s.repoWhereItStays("tool-a-slow", "sleep 1 && echo uninstalled-tool-a-slow")
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(ns))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
	env1.WaitForIdleQueue(s.T())
	s.Equal(http.StatusAccepted, tc1.Uninstall(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateUninstalling, 120*time.Second)
	env1.CloseCrashing()

	env2 := s.NewEnvWithHome(home)
	env2.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
	env2.Close()
}

func (s *CrashSuite) TestCrash_MidUpdate_Recovery() {
	home := s.T().TempDir()
	ns, storer := s.repoWhereItStays("tool-with-update", "sleep 1 && echo updated")

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(ns))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)

	var moved string
	s.Repos.Mutate(func() { moved = kit.MoveTagToNewCommit(s.T(), storer, "v1") })
	s.Equal(http.StatusAccepted, tc1.Execute(ns, "_update", nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateUpdating, 120*time.Second)
	env1.CloseCrashing()

	env2 := s.NewEnvWithHome(home)
	tc2 := env2.TypedClient(s.T())
	env2.WaitForState(s.T(), ns, domain.ArrowStateOutdated, 120*time.Second)

	env2.WaitForIdleQueue(s.T())
	s.Equal(http.StatusAccepted, tc2.Execute(ns, "_update", map[string]string{"SECONDS": "0"}))
	kit.WaitForDetail(s.T(), tc2, ns, "the next update installed the moved commit", 120*time.Second,
		func(d dto.ArrowDetailDTO, status int) bool {
			return status == http.StatusOK &&
				d.InstalledCommit == moved &&
				d.Available == nil &&
				d.State == string(domain.ArrowStateReady)
		},
	)
	env2.Close()
}

// TestCrash_Running_AlivePID_Recovery: env closes while service-running is in running state
// but WITHOUT killing the OS process (CloseWithoutKilling).
// env2 opens with the same home — recoverTransients detects the PID is alive → detached.
func (s *CrashSuite) TestCrash_Running_AlivePID_Recovery() {
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(kit.NSFor("quiver-test/service-running", "v1")))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(kit.NSFor("quiver-test/service-running", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateReady, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Execute(kit.NSFor("quiver-test/service-running", "v1"), "start", nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateRunning, 120*time.Second)
	env1.WaitForActivePID(s.T(), kit.NSFor("quiver-test/service-running", "v1"), 120*time.Second)
	env1.CloseWithoutKilling()

	env2 := s.NewEnvWithHome(home)
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateDetached, 120*time.Second)
	env2.Close()
}

// TestCrash_Detached_StopTerminatesProcess: env closes without killing a running process (detached).
// env2 opens, finds the process detached, then calls Stop → process is killed → ready.
func (s *CrashSuite) TestCrash_Detached_StopTerminatesProcess() {
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(kit.NSFor("quiver-test/service-running", "v1")))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(kit.NSFor("quiver-test/service-running", "v1"), nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateReady, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Execute(kit.NSFor("quiver-test/service-running", "v1"), "start", nil))
	env1.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateRunning, 120*time.Second)
	env1.WaitForActivePID(s.T(), kit.NSFor("quiver-test/service-running", "v1"), 120*time.Second)
	env1.CloseWithoutKilling()

	env2 := s.NewEnvWithHome(home)
	tc2 := env2.TypedClient(s.T())
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateDetached, 120*time.Second)

	s.Equal(http.StatusAccepted, tc2.Stop(kit.NSFor("quiver-test/service-running", "v1")))
	env2.WaitForState(s.T(), kit.NSFor("quiver-test/service-running", "v1"), domain.ArrowStateReady, 120*time.Second)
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

func (s *CrashSuite) TestCrash_MidStop_Recovery() {
	ns, _ := s.repoWhereItStays("service-stopping-slow", "sleep 1")
	home := s.T().TempDir()

	env1 := s.NewEnvWithHome(home)
	tc1 := env1.TypedClient(s.T())
	s.Equal(http.StatusCreated, tc1.Add(ns))
	env1.WaitForListLen(s.T(), 1, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Install(ns, nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Execute(ns, "execute", nil))
	env1.WaitForState(s.T(), ns, domain.ArrowStateRunning, 120*time.Second)
	s.Equal(http.StatusAccepted, tc1.Stop(ns))
	env1.WaitForState(s.T(), ns, domain.ArrowStateStopping, 120*time.Second)
	env1.CloseCrashing()

	env2 := s.NewEnvWithHome(home)
	env2.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
	env2.Close()
}
