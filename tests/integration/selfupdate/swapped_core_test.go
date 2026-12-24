//go:build integration

package selfupdate_test

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/selfupdate"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type swappedCore struct {
	suite   *SelfUpdateSuite
	home    string
	self    string
	commits map[string]string
	running *kit.Env
	jobID   string

	isUnregistered bool
}

func (s *SelfUpdateSuite) updatedCore() *swappedCore {
	storer := kit.BuildTaggedRepo(s.T(), oldBuild, updatingTo("1"))
	kit.AddTaggedCommitToRepo(s.T(), storer, newBuild, updatingTo("2"))
	s.Repos.Set(selfNamespace, storer)
	core := &swappedCore{
		suite: s, home: s.T().TempDir(), self: filepath.Join(s.T().TempDir(), "quiver"),
		commits: map[string]string{oldBuild: kit.TagCommit(s.T(), storer, oldBuild), newBuild: kit.TagCommit(s.T(), storer, newBuild)},
	}
	s.Require().NoError(os.WriteFile(core.self, []byte(oldBuild), 0o600))
	core.running = kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, core.home, kit.WithBuild(oldBuild, core.commits[oldBuild], "stable"))
	core.jobID = kit.Begin(s.T(), core.running.CLIClient(s.T()), stableRow, "update")
	kit.WaitForLastReturn(s.T(), core.running.TypedClient(s.T()), stableRow, 1, time.Minute)
	kit.WaitForJob(s.T(), core.running.CLIClient(s.T()), core.jobID, kit.InStage("installing"))
	return core
}

func (c *swappedCore) swap(
	end func(env *kit.Env),
	health func(
		ctx context.Context,
		running *kit.Env,
	) error,
) error {
	release := filepath.Join(c.suite.T().TempDir(), "quiver-new")
	c.suite.Require().NoError(os.WriteFile(release, []byte(newBuild), 0o600))
	updater := &selfupdate.Updater{
		Self:      c.self,
		Alive:     func(int) bool { return false },
		Listening: func(context.Context) bool { return false },
		Start:     c.start,
		Health:    func(ctx context.Context) error { return health(ctx, c.running) },
		Shutdown: func(context.Context) (dto.ShutdownDTO, error) {
			end(c.running)
			return dto.ShutdownDTO{Exe: c.self}, nil
		},
	}
	return updater.Run(c.suite.T().Context(), release)
}

func (c *swappedCore) start(
	exe string,
	_ []string,
	_ string,
) (selfupdate.Daemon, error) {
	build, err := os.ReadFile(exe)
	if err != nil {
		return nil, err
	}
	c.running = kit.BuildEnv(c.suite.T(), c.suite.Repos, c.suite.CollectionRepos, c.home,
		kit.WithBuild(string(build), c.commits[string(build)], "stable"),
		kit.WithManifoldWrapper(c.offline))
	return startedCore{Env: c.running}, nil
}

func (c *swappedCore) offline(
	inner manifold.Manifold,
) manifold.Manifold {
	if c.isUnregistered {
		return unregistered{noVersionCheck{Manifold: inner}}
	}
	return noVersionCheck{Manifold: inner}
}

func (c *swappedCore) says() []string {
	t := c.suite.T()
	c.suite.Require().NoError(c.running.CLIClient(t).Health(t.Context()))
	job := kit.WaitForJob(t, c.running.CLIClient(t), c.jobID, kit.Finished)
	row := c.suite.getDetail(c.running.TypedClient(t), stableRow)
	file, err := os.ReadFile(c.self)
	c.suite.Require().NoError(err)
	return []string{job.Stage, row.InstalledCommit, row.Name, string(file)}
}
