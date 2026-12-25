//go:build integration

package selfupdate_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/selfupdate"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type swappedCore struct {
	suite   *SelfUpdateSuite
	home    string
	self    string
	commits map[string]string
	running *kit.Env
	host    *heldHost
	release func()

	cannotStart string
	isSilent    bool
}

func (s *SelfUpdateSuite) newCore() *swappedCore {
	return s.newCoreUpdatedBy(`curl -sf -o held "%s"`)
}

func (s *SelfUpdateSuite) newCoreUpdatedBy(
	command string,
) *swappedCore {
	url, release := kit.NewFileServer(s.T()).ServeHalf("held", []byte("the release"))
	storer := kit.BuildTaggedRepo(s.T(), oldBuild, updatingTo("1", "echo updated"))
	kit.AddTaggedCommitToRepo(s.T(), storer, newBuild, updatingTo("2", fmt.Sprintf(command, url)))
	s.Repos.Set(selfNamespace, storer)
	core := &swappedCore{
		suite: s, home: s.T().TempDir(), self: filepath.Join(s.T().TempDir(), "quiver"), host: newHeldHost(), release: release,
		commits: map[string]string{oldBuild: kit.TagCommit(s.T(), storer, oldBuild), newBuild: kit.TagCommit(s.T(), storer, newBuild)},
	}
	core.put(oldBuild)
	core.startSelf()
	return core
}

func (c *swappedCore) beginUpdate() (jobID string) {
	t := c.suite.T()
	jobID = kit.Begin(t, c.running.CLIClient(t), stableRow, "update")
	kit.WaitForStep(t, c.running.CLIClient(t), stableRow)
	return jobID
}

func (c *swappedCore) leaveAfterItRecorded() (jobID string) {
	jobID = c.beginUpdate()
	c.release()
	job := kit.WaitForJob(c.suite.T(), c.running.CLIClient(c.suite.T()), jobID, kit.Finished)
	c.suite.Equal("done", job.Stage)
	c.running.CloseWithoutKilling()
	return jobID
}

func (c *swappedCore) leaveWhileItRecords() (jobID string) {
	jobID = c.untilItRecords()
	left := sync.WaitGroup{}
	left.Go(c.running.CloseWithoutKilling)
	close(c.host.answers)
	left.Wait()
	return jobID
}

func (c *swappedCore) killedBeforeItRecorded() (jobID string) {
	jobID = c.untilItRecords()
	c.running.CloseCrashing()
	return jobID
}

func (c *swappedCore) leaveWhileItsStepsRun() (jobID string) {
	jobID = c.beginUpdate()
	c.running.CloseWithoutKilling()
	c.release()
	return jobID
}

func (c *swappedCore) untilItRecords() (jobID string) {
	jobID = c.beginUpdate()
	c.host.isHeld.Store(true)
	c.release()
	<-c.host.asked
	return jobID
}

func (c *swappedCore) swap(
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
		Shutdown:  func(context.Context) (dto.ShutdownDTO, error) { return dto.ShutdownDTO{Exe: c.self}, nil },
	}
	return updater.Run(c.suite.T().Context(), release)
}

func (c *swappedCore) startsAll() {
	c.cannotStart = ""
}

func (c *swappedCore) startsButNeverAnswers() {
	c.isSilent = true
}

func (c *swappedCore) cannotStartTheNewBuild() {
	c.cannotStart = newBuild
}

func (c *swappedCore) put(
	build string,
) {
	c.suite.Require().NoError(os.WriteFile(c.self, []byte(build), 0o600))
}

func (c *swappedCore) startSelf() {
	_, err := c.start(c.self, nil, "")
	c.suite.Require().NoError(err)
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
	if string(build) == c.cannotStart {
		return nil, assert.AnError
	}
	c.host.isHeld.Store(false)
	options := []kit.EnvOption{
		kit.WithBuild(string(build), c.commits[string(build)], "stable"), kit.WithManifoldWrapper(c.host.wrap),
	}
	if c.isSilent && string(build) == newBuild {
		options = append(options, kit.WithoutAnswers())
	}
	c.running = kit.BuildEnv(c.suite.T(), c.suite.Repos, c.suite.CollectionRepos, c.home, options...)
	return startedCore{Env: c.running}, nil
}

func (c *swappedCore) state(
	jobID string,
) state {
	t := c.suite.T()
	job := kit.WaitForJob(t, c.running.CLIClient(t), jobID, kit.Finished)
	row := c.suite.getDetail(c.running.TypedClient(t), stableRow)
	file, err := os.ReadFile(c.self)
	c.suite.Require().NoError(err)
	return state{Job: job.Stage, Commit: row.InstalledCommit, Name: row.Name, File: string(file), IsOutdated: row.Outdated}
}
