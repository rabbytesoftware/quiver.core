//go:build integration

package downloads_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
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

func (s *DownloadsSuite) forgetManifests(
	home string,
) {
	vault := filepath.Join(home, "vault")
	s.Require().DirExists(vault)
	s.Require().NoError(os.RemoveAll(vault))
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
	kit.WaitReceived(s.T(), daemon.Client, jobID, int64(len(library)+len(app)/2))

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
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", contentOf("held"))
	ns := kit.NSFor("quiver-test/slow", "v1")
	arrows := s.manifestFolder(map[string]string{
		"slow": installing(runStep(`curl -sf -o held "` + url + `"`)),
	})
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	jobID := kit.Begin(s.T(), daemon.Client, ns, "install")
	kit.WaitForJob(s.T(), daemon.Client, jobID, kit.InStage("installing"))

	daemon.Kill()
	release()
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

func (s *DownloadsSuite) TestRestart_KilledWhileInstallingADependency_ItsStepIsEndedFirst() {
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", contentOf("held"))
	defer release()
	libraryNS, appNS := kit.NSFor("quiver-test/library", "v1"), kit.NSFor("quiver-test/app", "v1")
	arrows := s.manifestFolder(map[string]string{
		"library": installing(runStep(`curl -sf -o held "` + url + `"`)),
		"app":     dependingOn(libraryNS, runStep("echo installed")),
	})
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), appNS))
	jobID := kit.Begin(s.T(), daemon.Client, appNS, "install")
	kit.WaitForJob(s.T(), daemon.Client, jobID, kit.InStage("installing"))
	kit.WaitForStep(s.T(), daemon.Client, libraryNS)
	files.WaitHeld()

	daemon.Kill()
	restarted := kit.StartDaemon(s.T(), home, arrows)

	job := kit.WaitForJob(s.T(), restarted.Client, jobID, kit.Finished)
	library, err := restarted.GetRuntime(s.T().Context(), libraryNS)
	s.Require().NoError(err)
	s.Equal(string(domain.ArrowStateAbsent), library.State, "its step has ended before the job")
	files.WaitDropped()
	s.Require().NotNil(job.Failure)
	s.Equal("interrupted", job.Failure.Code)
	release()
	again := kit.Begin(s.T(), restarted.Client, appNS, "install")
	s.Equal("done", kit.WaitForJob(s.T(), restarted.Client, again, kit.Finished).Stage)
}

func versioned(
	name string,
	uninstallURL string,
	update string,
) string {
	uninstall := `'curl -sf -o gone "` + uninstallURL + `"'`
	return strings.NewReplacer("quiver-test.downloads", name, "echo uninstalled", uninstall).Replace(updating(update))
}

func (s *DownloadsSuite) TestRestart_KilledWhileUpdating_TheInstalledVersionIsThereAsItWas() {
	testCases := []struct {
		name  string
		vault func(
			home string,
			ns string,
		)
	}{
		{"the vault has its manifest", s.keepVaultFiles},
		{"the vault has lost its manifest", s.loseVaultFiles},
		{"the state of another arrow can't be read", s.spoilAnother},
	}
	for _, tc := range testCases {
		s.Run(tc.name, func() { s.checkKilledWhileUpdating(tc.vault) })
	}
}

func (s *DownloadsSuite) keepVaultFiles(
	_ string,
	_ string,
) {
}

func (s *DownloadsSuite) spoilAnother(
	home string,
	_ string,
) {
	kit.SpoilRuntime(s.T(), home, kit.NSFor("quiver-test/another", "v1"))
}

func (s *DownloadsSuite) loseVaultFiles(
	home string,
	ns string,
) {
	files, err := filepath.Glob(filepath.Join(home, "vault", vault.FolderName(domain.Namespace(ns))+".*"))
	s.Require().NoError(err)
	s.Require().NotEmpty(files)
	for _, file := range files {
		s.Require().NoError(os.Remove(file))
	}
}

func (s *DownloadsSuite) checkKilledWhileUpdating(
	whileDead func(
		home string,
		ns string,
	),
) {
	files, host := kit.NewFileServer(s.T()), &quietHost{}
	url, release := files.ServeHalf("held", contentOf("held"))
	before := s.manifestFolder(map[string]string{
		"cut": versioned("before", files.Serve("before", nil), runStep("echo updated")),
	})
	after := s.manifestFolder(map[string]string{
		"cut": versioned("after", files.Serve("after", nil), runStep(`curl -sf -o held "`+url+`"`)),
	})
	ns, home := kit.NSFor("quiver-test/cut", "v1"), s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, before)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "install"), kit.Finished)
	installed, err := daemon.GetArrow(s.T().Context(), ns)
	s.Require().NoError(err)
	daemon.Kill()
	whileDead(home, ns)
	daemon = kit.StartDaemon(s.T(), home, after)
	jobID := kit.Begin(s.T(), daemon.Client, ns, "update")
	kit.WaitForArrowState(s.T(), daemon.Client, ns, domain.ArrowStateUpdating)

	daemon.Kill()
	whileDead(home, ns)
	release()
	host.quiet.Store(true)
	env := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home, kit.WithManifoldWrapper(host.wrap))

	job := kit.WaitForJob(s.T(), env.CLIClient(s.T()), jobID, kit.Finished)
	s.Require().NotNil(job.Failure)
	s.Equal("interrupted", job.Failure.Code)
	detail, status := env.TypedClient(s.T()).GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.Equal(string(domain.ArrowStateOutdated), detail.State, "installed, with the new version still ahead")
	s.Equal("before", detail.Name)
	s.Equal(installed.InstalledCommit, detail.InstalledCommit)
	s.Require().Equal(http.StatusAccepted, env.TypedClient(s.T()).Uninstall(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateAbsent, stateDeadline)
	s.Len(files.RangesAsked("before"), 1, "the steps of the installed version take it away")
	s.Empty(files.RangesAsked("after"))
}

func (s *DownloadsSuite) TestRestart_AStateNobodyCanRead_IsSaidAndTheArrowCanBeAddedAgain() {
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", contentOf("held"))
	defer release()
	gone := files.Serve("gone", nil)
	before := s.manifestFolder(map[string]string{"cut": versioned("before", gone, runStep("echo updated"))})
	after := s.manifestFolder(map[string]string{"cut": versioned("after", gone, runStep(`curl -sf -o held "`+url+`"`))})
	ns, home := kit.NSFor("quiver-test/cut", "v1"), s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, before)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "install"), kit.Finished)
	daemon.Kill()
	daemon = kit.StartDaemon(s.T(), home, after)
	jobID := kit.Begin(s.T(), daemon.Client, ns, "update")
	kit.WaitForStep(s.T(), daemon.Client, ns)
	daemon.Kill()
	kit.SpoilRuntime(s.T(), home, ns)
	s.forgetManifests(home)

	daemon = kit.StartDaemon(s.T(), home, s.manifestFolder(nil))

	job := kit.WaitForJob(s.T(), daemon.Client, jobID, kit.Finished)
	s.Require().NotNil(job.Failure)
	s.Equal("state_unreadable", job.Failure.Code)
	s.Equal(map[string]any{"namespaces": []any{ns}}, job.Failure.Detail)
	s.Require().NoError(daemon.RemoveArrow(s.T().Context(), ns))
	daemon.Kill()
	daemon = kit.StartDaemon(s.T(), home, after)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
	again := kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "install"), kit.Finished)
	s.Equal("done", again.Stage, "%+v", again.Failure)
	kit.WaitForArrowState(s.T(), daemon.Client, ns, domain.ArrowStateReady)
}

func (s *DownloadsSuite) TestRestart_KilledWhileTakingADependencyAway_WhatItNeededGoesToo() {
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", contentOf("held"))
	defer release()
	baseNS, libraryNS, appNS := kit.NSFor("quiver-test/base", "v1"), kit.NSFor("quiver-test/library", "v1"), kit.NSFor("quiver-test/app", "v1")
	library := dependingOn(baseNS, runStep("echo installed"))
	arrows := s.manifestFolder(map[string]string{
		"base":    installing(runStep("echo installed")),
		"library": strings.Replace(library, "echo uninstalled", `'curl -sf -o gone "`+url+`"'`, 1),
		"app":     dependingOn(libraryNS, runStep("echo installed")),
	})
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), appNS))
	kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, appNS, "install"), kit.Finished)
	_, _, err := daemon.ExecuteMethod(s.T().Context(), appNS, "uninstall", nil)
	s.Require().NoError(err)
	kit.WaitForStep(s.T(), daemon.Client, libraryNS)
	files.WaitHeld()

	daemon.Kill()
	restarted := kit.StartDaemon(s.T(), home, arrows)

	kit.WaitForArrowState(s.T(), restarted.Client, libraryNS, domain.ArrowStateAbsent)
	files.WaitDropped()
	kit.WaitForArrowState(s.T(), restarted.Client, baseNS, domain.ArrowStateAbsent)
}

func (s *DownloadsSuite) TestRestart_ADependencyNobodyCanRead_IsTakenOutAndComesBackWithItsParent() {
	libraryNS, appNS := kit.NSFor("quiver-test/library", "v1"), kit.NSFor("quiver-test/app", "v1")
	arrows := s.manifestFolder(map[string]string{
		"library": installing(runStep("echo installed")),
		"app":     dependingOn(libraryNS, runStep("echo installed")),
	})
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, arrows)
	s.Require().NoError(daemon.AddArrow(s.T().Context(), appNS))
	kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, appNS, "install"), kit.Finished)
	daemon.Kill()
	kit.SpoilRuntime(s.T(), home, libraryNS)
	daemon = kit.StartDaemon(s.T(), home, arrows)

	s.Require().NoError(daemon.RemoveArrow(s.T().Context(), libraryNS))
	job := kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, appNS, "install"), kit.Finished)

	s.Equal("done", job.Stage, "%+v", job.Failure)
	kit.WaitForArrowState(s.T(), daemon.Client, libraryNS, domain.ArrowStateReady)
	s.Require().Error(daemon.RemoveArrow(s.T().Context(), libraryNS), "the app needs it again")
}

func (s *DownloadsSuite) TestRestart_AnotherRowNobodyCanRead_AndNoManifestToFetch_TheJobEnds() {
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", contentOf("held"))
	defer release()
	strangerNS, libraryNS, appNS := kit.NSFor("quiver-test/stranger", "v1"), kit.NSFor("quiver-test/library", "v1"), kit.NSFor("quiver-test/app", "v1")
	manifests := map[string]string{
		"stranger": installing(runStep("echo installed")),
		"library":  installing(runStep("echo installed")),
		"app":      dependingOn(libraryNS, runStep("echo installed")),
	}
	home := s.T().TempDir()
	daemon := kit.StartDaemon(s.T(), home, s.manifestFolder(manifests))
	for _, ns := range []string{strangerNS, appNS} {
		s.Require().NoError(daemon.AddArrow(s.T().Context(), ns))
		kit.WaitForJob(s.T(), daemon.Client, kit.Begin(s.T(), daemon.Client, ns, "install"), kit.Finished)
	}
	daemon.Kill()
	kit.SpoilRuntime(s.T(), home, libraryNS)
	manifests["app"] += "      update:\n" + runStep(`curl -sf -o held "`+url+`"`)
	daemon = kit.StartDaemon(s.T(), home, s.manifestFolder(manifests))
	s.Require().NoError(daemon.RemoveArrow(s.T().Context(), libraryNS))
	jobID := kit.Begin(s.T(), daemon.Client, appNS, "update")
	kit.WaitForStep(s.T(), daemon.Client, appNS)
	daemon.Kill()
	kit.SpoilRuntime(s.T(), home, strangerNS)
	s.forgetManifests(home)

	daemon = kit.StartDaemon(s.T(), home, s.manifestFolder(nil))

	job := kit.WaitForJob(s.T(), daemon.Client, jobID, kit.Finished)
	s.Require().NotNil(job.Failure)
	s.Equal("state_unreadable", job.Failure.Code)
	s.Equal(map[string]any{"namespaces": []any{strangerNS}}, job.Failure.Detail)
	kit.WaitForArrowState(s.T(), daemon.Client, appNS, domain.ArrowStateOutdated)
	s.Require().NoError(daemon.RemoveArrow(s.T().Context(), strangerNS))
}
