//go:build integration

package selfupdate_test

import (
	"context"
	"strings"

	"github.com/stretchr/testify/assert"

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

func (s *SelfUpdateSuite) TestSelfUpdate_AGoodUpdate_NamesTheNewBuild() {
	for name, leave := range s.waysToLeave() {
		s.Run(name, func() {
			core := s.newCore()
			defer s.Repos.Delete(selfNamespace)
			jobID := leave(core)

			s.Require().NoError(core.swap(s.healthy))

			s.Equal(state{Job: "done", Commit: core.commits[newBuild], Name: "Quiver Core", File: newBuild}, core.state(jobID))
		})
	}
}

func (s *SelfUpdateSuite) TestSelfUpdate_ASwapThatIsRolledBack_IsOfferedAgain() {
	for name, leave := range s.waysToLeave() {
		s.Run(name+", the new build never answers", func() { s.checkRolledBack(leave, (*swappedCore).startsAll) })
		s.Run(name+", the new build can't start", func() { s.checkRolledBack(leave, (*swappedCore).cannotStartTheNewBuild) })
	}
}

func (s *SelfUpdateSuite) checkRolledBack(
	leave func(core *swappedCore) string,
	arrange func(core *swappedCore),
) {
	core := s.newCore()
	defer s.Repos.Delete(selfNamespace)
	arrange(core)
	jobID := leave(core)

	s.Require().ErrorIs(core.swap(s.silent), assert.AnError)

	s.checkOfferedAgain(core, jobID)
}

func (s *SelfUpdateSuite) checkOfferedAgain(
	core *swappedCore,
	jobID string,
) {
	connected := core.running.CLIClient(s.T())
	s.Require().NoError(connected.RefreshArrow(s.T().Context(), stableRow))
	s.Equal(state{
		Job: "done", Commit: core.commits[oldBuild], Name: "Quiver Core", File: oldBuild, IsOutdated: true,
	}, core.state(jobID))

	again := kit.Begin(s.T(), connected, stableRow, "update")

	s.NotEqual(jobID, again)
	s.Equal("done", kit.WaitForJob(s.T(), connected, again, kit.Finished).Stage)
	queue, err := connected.Downloads(s.T().Context())
	s.Require().NoError(err)
	for _, job := range queue.Jobs {
		s.NotNil(job.FinishedAt, "%+v", job)
	}
}

func (s *SelfUpdateSuite) TestSelfUpdate_CoreIsKilledInTheMiddleOfTheSwap_AndStartedAgain() {
	for name, leave := range s.waysToLeave() {
		s.Run(name, func() {
			core := s.newCore()
			defer s.Repos.Delete(selfNamespace)
			jobID := leave(core)
			core.put(newBuild)
			core.startSelf()
			core.running.CloseCrashing()

			core.startSelf()

			s.Equal(state{Job: "done", Commit: core.commits[newBuild], Name: "Quiver Core", File: newBuild}, core.state(jobID))
		})
	}
}

func (s *SelfUpdateSuite) waysToLeave() map[string]func(core *swappedCore) string {
	return map[string]func(core *swappedCore) string{
		"after it recorded":             (*swappedCore).leaveAfterItRecorded,
		"told to stop while it records": (*swappedCore).leaveWhileItRecords,
		"killed before it recorded":     (*swappedCore).killedBeforeItRecorded,
	}
}

func (s *SelfUpdateSuite) healthy(
	ctx context.Context,
	running *kit.Env,
) error {
	return running.CLIClient(s.T()).Health(ctx)
}

func (s *SelfUpdateSuite) silent(
	context.Context,
	*kit.Env,
) error {
	return assert.AnError
}
