//go:build integration

package downloads_test

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *DownloadsSuite) manifestFolder(
	manifests map[string]string,
) string {
	folder := s.T().TempDir()
	for name, manifest := range manifests {
		s.Require().NoError(os.WriteFile(filepath.Join(folder, name+".yaml"), []byte(manifest), 0o600))
	}
	return folder
}

func (s *DownloadsSuite) TestRestart_AKilledDownloadContinuesWhereItStopped() {
	files := kit.NewFileServer(s.T())
	library, app := contentOf("library"), contentOf("app")
	appURL, release := files.ServeHalf("app.bin", app)
	libraryNS, appNS := kit.NSFor("quiver-test/library", "v1"), kit.NSFor("quiver-test/app", "v1")
	arrows := s.manifestFolder(map[string]string{
		"library": installing(fetchStep(files.Serve("library.bin", library), "library.bin")),
		"app":     dependingOn(libraryNS, fetchStep(appURL, "app.bin")),
	})
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), appNS))
	jobID := kit.Begin(s.T(), daemon.Client, appNS, "install")
	kit.WaitReceived(s.T(), daemon.Client, jobID, len(library)+len(app)/2)

	daemon.Kill()
	release()
	restarted := kit.StartDaemon(s.T(), home, arrows)

	job := kit.WaitForJob(s.T(), restarted.Client, jobID, kit.Finished)
	s.Equal("done", job.Stage, "%+v", job.Failure)
	s.Equal([]string{""}, files.RangesAsked("library.bin"), "a whole file is not downloaded again")
	s.Equal([]string{"", "bytes=" + strconv.Itoa(len(app)/2) + "-"}, files.RangesAsked("app.bin"))
	installed, _ := s.installedFile(home, "app.bin")
	s.Equal(kit.DigestOf(app), kit.DigestOf(installed))
}

func (s *DownloadsSuite) TestRestart_KilledWhileInstalling_TheJobWasInterrupted() {
	busy := filepath.Join(s.T().TempDir(), "busy")
	s.Require().NoError(os.WriteFile(busy, nil, 0o600))
	ns := kit.NSFor("quiver-test/slow", "v1")
	arrows := s.manifestFolder(map[string]string{
		"slow": installing(runStep(`while [ -e "` + busy + `" ]; do sleep 0.1; done`)),
	})
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	jobID := kit.Begin(s.T(), daemon.Client, ns, "install")
	kit.WaitForJob(s.T(), daemon.Client, jobID, kit.InStage("installing"))

	daemon.Kill()
	s.Require().NoError(os.Remove(busy))
	restarted := kit.StartDaemon(s.T(), home, arrows)

	job := kit.WaitForJob(s.T(), restarted.Client, jobID, kit.Finished)
	s.Require().NotNil(job.Failure)
	s.Equal("interrupted", job.Failure.Code)
	runtime, err := restarted.GetRuntime(s.T().Context(), ns)
	s.Require().NoError(err)
	s.Equal(string(domain.ArrowStateAbsent), runtime.State)

	again := kit.Begin(s.T(), restarted.Client, ns, "install")
	s.NotEqual(jobID, again)
	s.Equal("done", kit.WaitForJob(s.T(), restarted.Client, again, kit.Finished).Stage)
}
