//go:build integration

package crash_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func TestMain(m *testing.M) { kit.Main(m) }

type CrashSuite struct{ kit.IntegrationSuite }

func TestCrashIntegration(t *testing.T) {
	suite.Run(t, new(CrashSuite))
}

func TestDaemon(
	t *testing.T,
) {
	kit.RunDaemon(t)
}

func (s *CrashSuite) manifestFolder(
	name string,
	manifest string,
) string {
	folder := s.T().TempDir()
	s.Require().NoError(os.WriteFile(filepath.Join(folder, name+".yaml"), []byte(manifest), 0o600))
	return folder
}

func (s *CrashSuite) heldIn(
	fixture string,
) (manifest string, files *kit.FileServer, release func()) {
	files = kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", []byte("held until the test lets it go"))
	manifest = string(kit.ReadFixture(s.T(), filepath.Join(fixture, "arrow.yaml")))
	const waits = `read line < "${LET_GO}";`
	s.Require().Contains(manifest, waits)
	return strings.ReplaceAll(manifest, waits, `curl -sf -o held "`+url+`" &&`), files, release
}

func (s *CrashSuite) requireInterrupted(
	daemon *kit.Daemon,
	ns string,
	jobID string,
	want domain.ArrowState,
) {
	job := kit.WaitForJob(s.T(), daemon.Client, jobID, kit.Finished)
	s.Require().NotNil(job.Failure)
	s.Equal("interrupted", job.Failure.Code)
	runtime, err := daemon.GetRuntime(s.T().Context(), ns)
	s.Require().NoError(err)
	s.Equal(string(want), runtime.State)
}

func (s *CrashSuite) requireInstalled(
	daemon *kit.Daemon,
	ns string,
	commit string,
) dto.ArrowDetailDTO {
	arrow, err := daemon.GetArrow(s.T().Context(), ns)
	s.Require().NoError(err)
	s.Require().Equal(commit, arrow.InstalledCommit)
	return arrow
}

func (s *CrashSuite) TestCrash_MidInstall_Recovery() {
	manifest, files, release := s.heldIn("tool-a-slow")
	defer release()
	home, arrows := s.T().TempDir(), s.manifestFolder("slow", manifest)
	ns := kit.NSFor("quiver-test/slow", "v1")
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	jobID := kit.Begin(s.T(), daemon.Client, ns, "install")
	kit.WaitForStep(s.T(), daemon.Client, ns)
	files.WaitHeld()

	daemon.Kill()

	s.requireInterrupted(kit.StartDaemon(s.T(), home, arrows), ns, jobID, domain.ArrowStateAbsent)
	files.WaitDropped()
}

func (s *CrashSuite) TestCrash_MidUninstall_Recovery() {
	manifest, files, release := s.heldIn("tool-a-slow")
	defer release()
	quickly := strings.Replace(manifest, "curl", "true || curl", 1)
	s.Require().NotEqual(manifest, quickly)
	home, arrows := s.T().TempDir(), s.manifestFolder("slow", quickly)
	ns := kit.NSFor("quiver-test/slow", "v1")
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "install"), kit.Finished)
	_, _, err := daemon.ExecuteMethod(s.T().Context(), ns, "uninstall", nil)
	s.Require().NoError(err)
	kit.WaitForStep(s.T(), daemon.Client, ns)
	files.WaitHeld()

	daemon.Kill()

	kit.WaitForArrowState(s.T(), kit.StartDaemon(s.T(), home, arrows).Client, ns, domain.ArrowStateReady)
	files.WaitDropped()
}

func (s *CrashSuite) TestCrash_MidUpdate_Recovery() {
	manifest, _, release := s.heldIn("tool-with-update")
	defer release()
	before, after := s.manifestFolder("updating", manifest), s.manifestFolder("updating", manifest+"\n")
	installedCommit, targetCommit := kit.SteadyCommit(s.T(), manifest), kit.SteadyCommit(s.T(), manifest+"\n")
	s.Require().NotEqual(installedCommit, targetCommit)
	home, ns := s.T().TempDir(), kit.NSFor("quiver-test/updating", "v1")
	daemon := kit.StartDaemon(s.T(), home, before)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "install"), kit.Finished)
	s.requireInstalled(daemon, ns, installedCommit)
	daemon.Kill()
	daemon = kit.StartDaemon(s.T(), home, after)
	jobID := kit.Begin(s.T(), daemon.Client, ns, "update")
	kit.WaitForArrowState(s.T(), daemon.Client, ns, domain.ArrowStateUpdating)

	daemon.Kill()
	daemon = kit.StartDaemon(s.T(), home, after)

	s.requireInterrupted(daemon, ns, jobID, domain.ArrowStateOutdated)
	s.requireInstalled(daemon, ns, installedCommit)
	release()
	again := kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "update"), kit.Finished)
	s.Equal("done", again.Stage, "%+v", again.Failure)
	updated := s.requireInstalled(daemon, ns, targetCommit)
	s.Nil(updated.Available)
	s.Equal(string(domain.ArrowStateReady), updated.State)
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
