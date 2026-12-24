//go:build integration

package selfupdate_test

import (
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	stableRow = selfNamespace + "@stable"
	oldBuild  = "stable-26.5.1"
	newBuild  = "stable-26.5.2"
)

func updatingTo(
	version string,
	command string,
) []byte {
	manifest := string(kit.BuildMinimalYAML("core-" + version))
	update := "      update:\n        - type: run\n          command: " + command + "\n          title: Update\n      uninstall:\n"
	return []byte(strings.Replace(manifest, "      uninstall:\n", update, 1))
}

func (s *SelfUpdateSuite) TestSelfUpdate_CoreEndsBeforeItsUpdateIsRecorded_TheBuildThatRunsDecides() {
	for name, runs := range map[string]struct {
		version string
		stage   string
	}{
		"the old build came back": {oldBuild, "failed"},
		"the new build runs":      {newBuild, "done"},
	} {
		s.Run(name, func() { s.checkWhoRuns(runs.version, runs.stage) })
	}
}

func (s *SelfUpdateSuite) checkWhoRuns(
	version string,
	stage string,
) {
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("held", []byte("the release"))
	storer := kit.BuildTaggedRepo(s.T(), oldBuild, updatingTo("1", "echo updated"))
	commits := map[string]string{oldBuild: kit.TagCommit(s.T(), storer, oldBuild)}
	kit.AddTaggedCommitToRepo(s.T(), storer, newBuild, updatingTo("2", `curl -sf -o held "`+url+`"`))
	commits[newBuild] = kit.TagCommit(s.T(), storer, newBuild)
	s.Repos.Set(selfNamespace, storer)
	defer s.Repos.Delete(selfNamespace)
	host := &heldHost{asked: make(chan struct{}, 8)}
	home := s.T().TempDir()
	before := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home,
		kit.WithBuild(oldBuild, commits[oldBuild], "stable"), kit.WithManifoldWrapper(host.wrap))
	jobID := kit.Begin(s.T(), before.CLIClient(s.T()), stableRow, "update")
	kit.WaitForStep(s.T(), before.CLIClient(s.T()), stableRow)
	host.isHeld.Store(true)
	release()
	<-host.asked
	before.CloseCrashing()

	after := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home, kit.WithBuild(version, commits[version], "stable"),
		kit.WithManifoldWrapper(func(inner manifold.Manifold) manifold.Manifold { return noVersionCheck{Manifold: inner} }))

	job := kit.WaitForJob(s.T(), after.CLIClient(s.T()), jobID, kit.Finished)
	s.Equal(stage, job.Stage, "%+v", job.Failure)
	row := s.getDetail(after.TypedClient(s.T()), stableRow)
	s.Equal(commits[version], row.InstalledCommit)
}
