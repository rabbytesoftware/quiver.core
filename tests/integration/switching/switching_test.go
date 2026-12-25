//go:build integration

package switching_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	appKey   = "quiver-test/world"
	oldTool  = "quiver-test/old-tool"
	newTool  = "quiver-test/new-tool"
	bothTool = "quiver-test/both-tool"
	patience = 60 * time.Second
)

type SwitchingSuite struct {
	kit.IntegrationSuite
}

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

func TestSwitchingIntegration(
	t *testing.T,
) {
	suite.Run(t, new(SwitchingSuite))
}

func (s *SwitchingSuite) publish(
	key string,
	releases ...string,
) {
	storer := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(releases[0]))
	for _, manifest := range releases[1:] {
		kit.AddTaggedCommitToRepo(s.T(), storer, "nightly", []byte(manifest))
	}
	s.Repos.Set(key, storer)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
}

func (s *SwitchingSuite) publishTools() {
	for _, key := range []string{oldTool, newTool, bothTool} {
		s.publish(key, manifestOf(filepath.Base(key), nil, method("install", "echo installed")))
	}
}

func (s *SwitchingSuite) publishWorld(
	nightlyUpdate string,
) {
	s.publishTools()
	s.publish(appKey,
		manifestOf("world stable", []string{toolOf(oldTool), toolOf(bothTool)},
			method("install", "echo stable > version"), method("update", "echo stable > version")),
		manifestOf("world nightly", []string{toolOf(newTool), toolOf(bothTool)},
			method("install", "echo nightly > version"), nightlyUpdate),
	)
}

func toolOf(
	key string,
) string {
	return kit.NSFor(key, "v1.0.0")
}

func (s *SwitchingSuite) install(
	env *kit.Env,
	quiver *client.Client,
	ns string,
) {
	s.Require().Equal(http.StatusCreated, env.TypedClient(s.T()).Add(ns))
	s.wait(quiver, kit.Begin(s.T(), quiver, ns, "install"), "done")
}

func (s *SwitchingSuite) wait(
	quiver *client.Client,
	jobID string,
	stage string,
) download.JobDTO {
	job := kit.WaitForJob(s.T(), quiver, jobID, kit.Finished)
	s.Require().Equal(stage, job.Stage, "%+v", job.Failure)
	return job
}

func (s *SwitchingSuite) begin(
	quiver *client.Client,
	ns string,
	selector string,
) (jobID string) {
	jobID, started, err := quiver.SwitchArrow(s.T().Context(), ns, selector, nil)
	s.Require().NoError(err)
	s.Require().True(started)
	return jobID
}

func (s *SwitchingSuite) folderOf(
	env *kit.Env,
	ns string,
) string {
	folder, err := env.Vault.WorkDir(s.T().Context(), domain.Namespace(ns))
	s.Require().NoError(err)
	return folder
}

func (s *SwitchingSuite) contentOf(
	folder string,
	name string,
) string {
	content, err := os.ReadFile(filepath.Join(folder, name))
	s.Require().NoError(err)
	return string(content)
}

func (s *SwitchingSuite) requireStates(
	env *kit.Env,
	want map[string]domain.ArrowState,
) {
	for ns, state := range want {
		env.WaitForState(s.T(), ns, state, patience)
	}
}

func (s *SwitchingSuite) TestSwitch_StableToNightlyAndBack_KeepsTheData() {
	s.publishWorld(method("update", "echo nightly > version"))
	stable, nightly := kit.NSFor(appKey, "stable"), kit.NSFor(appKey, "nightly")
	env := s.NewEnv()
	quiver, typed := env.CLIClient(s.T()), env.TypedClient(s.T())
	s.install(env, quiver, stable)
	folder := s.folderOf(env, stable)
	s.Require().NoError(os.WriteFile(filepath.Join(folder, "world.sav"), []byte("a world"), 0o600))
	before, _ := typed.GetDetail(stable)

	s.wait(quiver, s.begin(quiver, stable, "nightly"), "done")

	s.Equal("nightly\n", s.contentOf(folder, "version"))
	s.Equal("a world", s.contentOf(folder, "world.sav"))
	after, status := typed.GetDetail(nightly)
	s.Equal(http.StatusOK, status)
	s.Equal("world nightly", after.Name)
	s.Equal(before.InstalledAt, after.InstalledAt)
	s.Equal([]string{"nightly"}, s.versionsOf(typed))
	s.Equal(folder, s.folderOf(env, nightly))
	s.NotEqual(before.InstalledCommit, after.InstalledCommit)
	s.requireStates(env, map[string]domain.ArrowState{
		nightly: domain.ArrowStateReady, toolOf(newTool): domain.ArrowStateReady,
		toolOf(bothTool): domain.ArrowStateReady, toolOf(oldTool): domain.ArrowStateAbsent,
	})

	s.wait(quiver, s.begin(quiver, nightly, "stable"), "done")

	s.Equal("stable\n", s.contentOf(folder, "version"))
	s.Equal("a world", s.contentOf(folder, "world.sav"))
	back, _ := typed.GetDetail(stable)
	s.Equal(before.InstalledCommit, back.InstalledCommit)
	s.requireStates(env, map[string]domain.ArrowState{
		stable: domain.ArrowStateReady, toolOf(oldTool): domain.ArrowStateReady,
		toolOf(bothTool): domain.ArrowStateReady, toolOf(newTool): domain.ArrowStateAbsent,
	})
	s.Require().Equal(http.StatusAccepted, typed.Uninstall(stable, nil))
	env.WaitForState(s.T(), stable, domain.ArrowStateAbsent, patience)
	s.Require().Equal(http.StatusOK, typed.Remove(stable))
	s.NoDirExists(folder)
}

func (s *SwitchingSuite) TestSwitch_ItsStepsFail_NothingMoved() {
	s.publishWorld(method("update", "exit 3"))
	stable, nightly := kit.NSFor(appKey, "stable"), kit.NSFor(appKey, "nightly")
	env := s.NewEnv()
	quiver, typed := env.CLIClient(s.T()), env.TypedClient(s.T())
	s.install(env, quiver, stable)
	before, _ := typed.GetDetail(stable)

	job := s.wait(quiver, s.begin(quiver, stable, "nightly"), "failed")

	s.Equal("step_failed", job.Failure.Code)
	after, _ := typed.GetDetail(stable)
	s.Equal(before.InstalledCommit, after.InstalledCommit)
	s.Equal(before.Name, after.Name)
	s.requireStates(env, map[string]domain.ArrowState{
		stable: domain.ArrowStateReady, toolOf(oldTool): domain.ArrowStateReady,
		toolOf(bothTool): domain.ArrowStateReady, toolOf(newTool): domain.ArrowStateAbsent,
	})
	s.Require().Equal(http.StatusCreated, typed.Add(nightly), "the name is free again")
}

func (s *SwitchingSuite) TestSwitch_NothingInstalled_RenamesTheRow() {
	s.publishWorld(method("update", "echo nightly > version"))
	stable := kit.NSFor(appKey, "stable")
	env := s.NewEnv()
	quiver, typed := env.CLIClient(s.T()), env.TypedClient(s.T())
	s.Require().Equal(http.StatusCreated, typed.Add(stable))

	jobID, started, err := quiver.SwitchArrow(s.T().Context(), stable, "nightly", nil)

	s.Require().NoError(err)
	s.False(started)
	s.Empty(jobID)
	s.Equal([]string{"nightly"}, s.versionsOf(typed))
}

func (s *SwitchingSuite) TestSwitch_Uninstalled_TheFilesLeftInItsFolderGoAlong() {
	s.publishWorld(method("update", "echo nightly > version"))
	stable, nightly := kit.NSFor(appKey, "stable"), kit.NSFor(appKey, "nightly")
	env := s.NewEnv()
	quiver, typed := env.CLIClient(s.T()), env.TypedClient(s.T())
	s.install(env, quiver, stable)
	folder := s.folderOf(env, stable)
	s.Require().NoError(os.WriteFile(filepath.Join(folder, "world.sav"), []byte("a world"), 0o600))
	s.Require().Equal(http.StatusAccepted, typed.Uninstall(stable, nil))
	env.WaitForState(s.T(), stable, domain.ArrowStateAbsent, patience)

	_, started, err := quiver.SwitchArrow(s.T().Context(), stable, "nightly", nil)

	s.Require().NoError(err)
	s.False(started)
	s.Equal([]string{"nightly"}, s.versionsOf(typed))
	s.Equal(folder, s.folderOf(env, nightly))
	s.Equal("a world", s.contentOf(folder, "world.sav"))
}

func (s *SwitchingSuite) versionsOf(
	typed *kit.TypedClient,
) []string {
	listed, status := typed.List()
	s.Require().Equal(http.StatusOK, status)
	refs := []string{}
	for _, arrow := range listed {
		refs = append(refs, refsOf(arrow)...)
	}
	return refs
}

func refsOf(
	arrow dto.ArrowListItemDTO,
) []string {
	refs := []string{}
	if arrow.Namespace != strings.TrimSuffix(kit.NSFor(appKey, "v"), "@v") {
		return refs
	}
	for _, version := range arrow.Versions {
		refs = append(refs, version.Ref)
	}
	return refs
}
