//go:build integration

package selfupdate_test

import (
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	stableTag  = "stable-26.5"
	nightlyTag = "nightly-latest"

	nightlyManifest = `schema: "arrow@v0"
metadata:
  name: Quiver Core
targets:
  "*":
    lifecycle:
      update:
        - type: run
          title: Hand over
          command: 'echo handed over'
          timeout: 60s
          exit_on_failure: true
`
)

func configuredChannel() string {
	configured, _, err := config.Configured()
	if err != nil {
		return err.Error()
	}
	return configured.Arrows.SelfUpdateChannel
}

func (s *SelfUpdateSuite) ownVersions(
	tc *kit.TypedClient,
) []string {
	listed, status := tc.List()
	s.Require().Equal(http.StatusOK, status)
	refs := []string{}
	for _, arrow := range listed {
		for _, version := range arrow.Versions {
			refs = append(refs, version.Ref)
		}
	}
	return refs
}

func (s *SelfUpdateSuite) TestSwitch_CoresOwnRow_TheSettingAndTheNextStartAgree() {
	storer := kit.BuildTaggedRepo(s.T(), stableTag, []byte(nightlyManifest))
	kit.AddTaggedCommitToRepo(s.T(), storer, nightlyTag, []byte(nightlyManifest+"# newer\n"))
	s.Repos.Set(selfNamespace, storer)
	s.T().Cleanup(func() { s.Repos.Delete(selfNamespace) })
	s.T().Cleanup(func() { s.NoError(config.Save(config.Defaults())) })
	nightly := selfNamespace + "@" + nightlyTag
	first := s.NewEnv(kit.WithBuild(stableTag, "c1", "stable"))
	s.Require().Equal([]string{"stable"}, s.ownVersions(first.TypedClient(s.T())))
	quiver := first.CLIClient(s.T())

	jobID, started, err := quiver.SwitchArrow(s.T().Context(), selfNamespace, nightlyTag, nil)

	s.Require().NoError(err)
	s.Require().True(started)
	job := kit.WaitForJob(s.T(), quiver, jobID, kit.Finished)
	s.Require().Equal("done", job.Stage, "%+v", job.Failure)
	s.Equal(nightlyTag, configuredChannel())
	s.Equal([]string{nightlyTag}, s.ownVersions(first.TypedClient(s.T())))
	installed := s.getDetail(first.TypedClient(s.T()), nightly)
	s.Equal(nightlyTag, installed.ResolvedRef)
	first.CloseWithoutKilling()

	next := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, first.Home,
		kit.WithBuild(nightlyTag, installed.InstalledCommit, selfarrow.Channel(configuredChannel(), nightlyTag)))

	s.Equal([]string{nightlyTag}, s.ownVersions(next.TypedClient(s.T())))
	after := s.getDetail(next.TypedClient(s.T()), nightly)
	s.Equal(installed.InstalledCommit, after.InstalledCommit)
	s.Equal(string(domain.ArrowStateReady), after.State)
	s.Nil(after.Available)
}
