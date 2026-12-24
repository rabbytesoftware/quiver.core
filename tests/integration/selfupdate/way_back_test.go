//go:build integration

package selfupdate_test

import (
	"strings"
	"time"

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

func (s *SelfUpdateSuite) TestSelfUpdate_TheBuildThatRunsNext_SaysWhetherTheUpdateTook() {
	for name, runs := range map[string]struct {
		version string
		stage   string
		end     func(env *kit.Env)
	}{
		"the old build came back":             {oldBuild, "failed", (*kit.Env).CloseWithoutKilling},
		"the new build runs":                  {newBuild, "done", (*kit.Env).CloseWithoutKilling},
		"the old build is back after a crash": {oldBuild, "failed", (*kit.Env).CloseCrashing},
		"the new build runs after a crash":    {newBuild, "done", (*kit.Env).CloseCrashing},
	} {
		s.Run(name, func() { s.checkWhoRuns(runs.version, runs.stage, runs.end) })
	}
}

func (s *SelfUpdateSuite) checkWhoRuns(
	version string,
	stage string,
	end func(env *kit.Env),
) {
	storer := kit.BuildTaggedRepo(s.T(), oldBuild, updatingTo("1", "echo updated"))
	kit.AddTaggedCommitToRepo(s.T(), storer, newBuild, updatingTo("2", "echo updated"))
	commits := map[string]string{oldBuild: kit.TagCommit(s.T(), storer, oldBuild), newBuild: kit.TagCommit(s.T(), storer, newBuild)}
	s.Repos.Set(selfNamespace, storer)
	defer s.Repos.Delete(selfNamespace)
	home := s.T().TempDir()
	before := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home, kit.WithBuild(oldBuild, commits[oldBuild], "stable"))
	jobID := kit.Begin(s.T(), before.CLIClient(s.T()), stableRow, "update")
	kit.WaitForLastReturn(s.T(), before.TypedClient(s.T()), stableRow, 1, time.Minute)
	kit.WaitForJob(s.T(), before.CLIClient(s.T()), jobID, kit.InStage("installing"))
	s.Equal(commits[oldBuild], s.getDetail(before.TypedClient(s.T()), stableRow).InstalledCommit)
	end(before)

	after := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home, kit.WithBuild(version, commits[version], "stable"),
		kit.WithManifoldWrapper(func(inner manifold.Manifold) manifold.Manifold { return noVersionCheck{Manifold: inner} }))

	job := kit.WaitForJob(s.T(), after.CLIClient(s.T()), jobID, kit.Finished)
	s.Equal(stage, job.Stage, "%+v", job.Failure)
	s.Equal(commits[version], s.getDetail(after.TypedClient(s.T()), stableRow).InstalledCommit)
}
