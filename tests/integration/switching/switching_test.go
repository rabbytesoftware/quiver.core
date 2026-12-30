//go:build integration

package switching_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	wait = 120 * time.Second
	key  = "quiver-test/switched"
	tool = "quiver.test/quiver-test/tool-a@v1"

	manifest = `schema: "arrow@v0"
metadata:
  name: Switched
  description: test
variables:
  - name: GREETING
    description: What the install writes down
    type: string
    default: hello
  - name: BEGUN
    description: Where a held uninstall says that it has begun
    type: string
    default: /dev/null
  - name: LET_GO
    description: Where a held uninstall waits
    type: string
    default: /dev/null
netbridge:
  - name: api
    protocol: tcp
    default: 9310
    required: true
targets:
  "*":
    expose:
      cli:
        - name: switched
          path: "${INSTALL_PATH}/switched"
    tools:
      - quiver.test/quiver-test/tool-a@v1
    lifecycle:
      install:
        - type: run
          command: echo "${REF}" > "${WORKDIR}/switched"; echo "${GREETING} ${api}" > "${WORKDIR}/installed-${REF}"
          title: Install
          timeout: 10s
          exit_on_failure: true
      execute:
        - type: run
          command: echo executed
          title: Execute
          timeout: 10s
          exit_on_failure: true
      uninstall:
        - type: run
          command: echo begun > "${BEGUN}"; read line < "${LET_GO}"; echo uninstalled
          title: Uninstall
          timeout: 120s
          exit_on_failure: false
`
)

const (
	updating = `      update:
        - type: run
          command: echo "${REF}" > "${WORKDIR}/switched"; echo "${GREETING} ${api}" > "${WORKDIR}/updated-${REF}"
          title: Update
          timeout: 10s
          exit_on_failure: true
`
	unreachable = `      update:
        - type: fetch
          title: Download
          url: http://127.0.0.1:1/app
          to: ${WORKDIR}/switched
          timeout: 5s
          exit_on_failure: true
`
	needy = `      update:
        - type: run
          command: echo "${KEY}"
          title: Update
          timeout: 10s
          exit_on_failure: true
`
	endingItsClient = `      update:
        - type: run
          command: kill "${CLIENT}"
          title: End the client
          timeout: 10s
          exit_on_failure: true
`
	held = `      update:
        - type: run
          command: echo begun > "${BEGUN}"; read line < "${LET_GO}"
          title: Update
          timeout: 120s
          exit_on_failure: true
`
)

func withUpdate(
	steps string,
	variables ...string,
) []byte {
	content := strings.Replace(manifest, "      uninstall:\n", steps+"      uninstall:\n", 1)
	for _, name := range variables {
		content = strings.Replace(content, "netbridge:\n", "  - name: "+name+"\n    description: test\n    type: string\nnetbridge:\n", 1)
	}
	return []byte(content)
}

func TestMain(m *testing.M) { kit.Main(m) }

type SwitchingSuite struct{ kit.IntegrationSuite }

func TestSwitchingIntegration(t *testing.T) {
	suite.Run(t, new(SwitchingSuite))
}

func (s *SwitchingSuite) released(
	content []byte,
) (stable, beta string) {
	storer := kit.BuildTaggedRepo(s.T(), "v1.0.0", content)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v2.0.0-beta.1", append(slices.Clone(content), "# beta\n"...))
	s.Repos.Set(key, storer)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	return kit.NSFor(key, "stable"), kit.NSFor(key, "beta")
}

func (s *SwitchingSuite) folder(
	env *kit.Env,
	ns string,
) string {
	root, err := paths.NamespacesAt(env.Home)
	s.Require().NoError(err)
	return filepath.Join(root, filepath.FromSlash(ns))
}

func (s *SwitchingSuite) install(
	env *kit.Env,
	tc *kit.TypedClient,
	ns string,
	vars map[string]string,
) {
	s.Require().Equal(http.StatusCreated, tc.Add(ns))
	s.Require().Equal(http.StatusAccepted, tc.Install(ns, vars))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, wait)
	s.Require().NoError(os.WriteFile(filepath.Join(s.folder(env, ns), "save"), []byte("kept"), 0o600))
}

func (s *SwitchingSuite) assertGone(
	tc *kit.TypedClient,
	env *kit.Env,
	ns string,
) {
	rows, status := tc.List()
	s.Equal(http.StatusOK, status)
	for _, row := range rows {
		for _, version := range row.Versions {
			s.NotEqual(ns, string(domain.Namespace(row.Namespace).WithRef(version.Ref)))
		}
	}
	s.NoDirExists(s.folder(env, ns))
}

func (s *SwitchingSuite) assertFile(
	path string,
	want string,
) {
	got, err := os.ReadFile(path)
	s.Require().NoError(err)
	s.Equal(want, string(got))
}

func (s *SwitchingSuite) waitSettled(
	tc *kit.TypedClient,
	ns string,
	ref string,
) dto.ArrowDetailDTO {
	detail := kit.WaitForDetail(s.T(), tc, ns, "installed at "+ref, wait, func(d dto.ArrowDetailDTO, status int) bool {
		return status == http.StatusOK && d.State == string(domain.ArrowStateReady) && d.ResolvedRef == ref
	})
	kit.WaitForSettled(s.T(), tc, ns, wait)
	return detail
}

func (s *SwitchingSuite) waitOutdated(
	tc *kit.TypedClient,
	ns string,
) {
	detail := kit.WaitForDetail(s.T(), tc, ns, "an update is there", wait, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.State == string(domain.ArrowStateOutdated)
	})
	s.Equal("v1.0.0", detail.ResolvedRef)
	s.Require().NotNil(detail.Available)
	s.Equal("v2.0.0-beta.1", detail.Available.Ref)
}

func (s *SwitchingSuite) command(
	env *kit.Env,
) string {
	bin, err := paths.BinAt(env.Home)
	s.Require().NoError(err)
	return filepath.Join(bin, "switched")
}

func (s *SwitchingSuite) assertOldVersionWorks(
	env *kit.Env,
	tc *kit.TypedClient,
	stable string,
	beta string,
) {
	s.waitOutdated(tc, beta)
	s.assertGone(tc, env, stable)
	s.assertFile(filepath.Join(s.folder(env, beta), "save"), "kept")
	s.assertFile(s.command(env), "v1.0.0\n")
	s.Equal(http.StatusAccepted, tc.Execute(beta, "execute", nil))
}

func (s *SwitchingSuite) TestSwitch_AnInstalledArrow_KeepsWhatIsThePersons() {
	testCases := []struct {
		name string
		next []byte
		ran  string
	}{
		{name: "with update steps", next: withUpdate(updating), ran: "updated-v2.0.0-beta.1"},
		{name: "without update steps", next: []byte(manifest), ran: "installed-v2.0.0-beta.1"},
	}
	for _, tc := range testCases {
		s.Run(tc.name, func() {
			stable, beta := s.released(tc.next)
			env := s.NewEnv()
			client := env.TypedClient(s.T())
			s.install(env, client, stable, map[string]string{"GREETING": "ahoy"})

			row, status := client.Switch(stable, "beta", nil)

			s.Require().Equal(http.StatusAccepted, status)
			s.Equal(beta, row)
			detail := s.waitSettled(client, beta, "v2.0.0-beta.1")
			s.True(detail.UserInstalled)
			s.assertGone(client, env, stable)
			s.assertFile(filepath.Join(s.folder(env, beta), "save"), "kept")
			s.assertFile(filepath.Join(s.folder(env, beta), tc.ran), "ahoy 9310\n")
			s.assertFile(s.command(env), "v2.0.0-beta.1\n")
			s.NotContains(env.StateHistory(tool), string(domain.ArrowStateUninstalling))
			s.NotContains(env.StateHistory(stable), string(domain.ArrowStateUninstalling))
			env.Close()
		})
	}
}

func (s *SwitchingSuite) TestSwitch_WhatTheLastRunPrintedGoesAlong() {
	stable, beta := s.released(withUpdate(updating))
	env := s.NewEnv()
	tc, client := env.TypedClient(s.T()), env.Client(s.T())
	s.install(env, tc, stable, nil)
	s.Require().Equal(http.StatusAccepted, tc.Execute(stable, "execute", nil))
	executed := kit.WaitForDetail(s.T(), tc, stable, "it was executed", wait, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.State == string(domain.ArrowStateReady) && d.LastReturn != nil && d.LastReturn.Method == domain.MethodExecute
	})

	_, status := tc.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	s.waitSettled(tc, beta, "v2.0.0-beta.1")
	resp := client.ReadOutput(beta, "")
	defer resp.Body.Close()
	var answer struct {
		Data output.DTO `json:"data"`
	}
	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&answer))
	s.Equal(output.DTO{Method: "execute", ExecutionID: executed.LastReturn.ExecutionID, Text: "executed\n", Next: 9}, answer.Data)
	old := client.ReadOutput(stable, "")
	defer old.Body.Close()
	s.Equal(http.StatusNotFound, old.StatusCode)
	logs, err := paths.LogsAt(env.Home)
	s.Require().NoError(err)
	files, err := filepath.Glob(filepath.Join(logs, "output", fmt.Sprintf("%x", sha256.Sum256([]byte(stable)))[:12]+"*"))
	s.Require().NoError(err)
	s.Empty(files)
}

func (s *SwitchingSuite) TestSwitch_RightAfterASwitch_WaitsForWhatSettles() {
	stable, beta := s.released(withUpdate(updating))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, nil)

	for _, hop := range [][2]string{{stable, beta}, {beta, stable}, {stable, beta}} {
		row, status := tc.Switch(hop[0], domain.Namespace(hop[1]).Ref(), nil)
		s.Require().Equal(http.StatusAccepted, status)
		s.Equal(hop[1], row)
		kit.WaitForDetail(s.T(), tc, row, "the update's steps ended", wait, func(
			d dto.ArrowDetailDTO,
			_ int,
		) bool {
			return d.ActiveRun == nil && d.LastReturn != nil && d.LastReturn.Method == domain.MethodUpdate
		})
	}
	s.waitSettled(tc, beta, "v2.0.0-beta.1")
}

func (s *SwitchingSuite) TestSwitch_ADownloadThatFails_LeavesTheOldVersionWorking() {
	stable, beta := s.released(withUpdate(unreachable))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, map[string]string{"GREETING": "ahoy"})

	_, status := tc.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	failed := kit.WaitForDetail(s.T(), tc, beta, "the failed run", wait, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.LastReturn != nil && d.LastReturn.Method == domain.MethodUpdate
	})
	s.Equal("failed", failed.LastReturn.Outcome)
	s.assertOldVersionWorks(env, tc, stable, beta)
}

func (s *SwitchingSuite) TestSwitch_AValueThatIsMissing_CanBeGivenTheNextTime() {
	stable, beta := s.released(withUpdate(needy, "KEY"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, nil)

	row, refused := tc.Switch(stable, "beta", nil)
	s.Equal(http.StatusUnprocessableEntity, refused)
	s.Equal(beta, row)
	s.waitOutdated(tc, beta)
	s.assertFile(s.command(env), "v1.0.0\n")
	_, again := tc.Switch(beta, "beta", map[string]string{"KEY": "given"})
	s.Require().Equal(http.StatusAccepted, again)

	s.waitSettled(tc, beta, "v2.0.0-beta.1")
	_, followed := tc.Switch(beta, "beta", nil)
	s.Equal(http.StatusConflict, followed)
	s.assertGone(tc, env, stable)
}

func (s *SwitchingSuite) TestSwitch_ARunThatEndsItsOwnClient_GoesOn() {
	stable, beta := s.released(withUpdate(endingItsClient, "CLIENT"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, nil)
	client := exec.Command("sleep", "600")
	s.Require().NoError(client.Start())

	_, status := tc.Switch(stable, "beta", map[string]string{"CLIENT": strconv.Itoa(client.Process.Pid)})

	s.Require().Equal(http.StatusAccepted, status)
	s.Require().Error(client.Wait())
	s.waitSettled(tc, beta, "v2.0.0-beta.1")
	s.assertGone(tc, env, stable)
}

func (s *SwitchingSuite) TestSwitch_EachKindOfSelectorToEachOther() {
	storer := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(manifest))
	commit := kit.TagCommit(s.T(), storer, "v1.0.0")
	kit.AddTaggedCommitToRepo(s.T(), storer, "v2.0.0", append([]byte(manifest), "# two\n"...))
	s.Repos.Set(key, storer)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	const channel, branch, tag = "stable", "master", "v1.0.0"
	refs := map[string]string{channel: "v2.0.0", branch: branch, tag: tag, commit: commit}
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	at := kit.NSFor(key, channel)
	s.install(env, tc, at, nil)

	for _, selector := range []string{
		branch, channel, tag, channel, commit, branch, tag, branch, commit, tag, commit, channel,
	} {
		row, status := tc.Switch(at, selector, nil)
		s.Require().Equal(http.StatusAccepted, status, "%s to %s", at, selector)
		s.Equal(kit.NSFor(key, selector), row)
		s.waitSettled(tc, row, refs[selector])
		s.assertGone(tc, env, at)
		s.assertFile(filepath.Join(s.folder(env, row), "save"), "kept")
		at = row
	}
}

func (s *SwitchingSuite) TestSwitch_AnArrowOthersNeed_IsRefusedAndKept() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.released([]byte(manifest))
	s.install(env, tc, kit.NSFor(key, "stable"), nil)

	_, status := tc.Switch(tool, "v2", nil)

	s.Equal(http.StatusUnprocessableEntity, status)
	detail, _ := tc.GetDetail(tool)
	s.Equal(string(domain.ArrowStateReady), detail.State)
}

func (s *SwitchingSuite) TestSwitch_AVersionThatIsNotThere_LosesNothing() {
	stable, _ := s.released([]byte(manifest))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, nil)

	_, status := tc.Switch(stable, "v9.9.9", nil)

	s.Equal(http.StatusBadRequest, status)
	detail, _ := tc.GetDetail(stable)
	s.Equal(string(domain.ArrowStateReady), detail.State)
	s.assertFile(filepath.Join(s.folder(env, stable), "save"), "kept")
}

func (s *SwitchingSuite) TestSwitch_CoreEndsDuringTheUpdate_LeavesTheFolderAtTheNewName() {
	home, step := s.T().TempDir(), kit.NewHeldStep(s.T())
	stable, beta := s.released(withUpdate(held))
	before := s.NewEnvWithHome(home)
	tc := before.TypedClient(s.T())
	s.install(before, tc, stable, nil)
	_, status := tc.Switch(stable, "beta", step.Vars())
	s.Require().Equal(http.StatusAccepted, status)
	step.WaitBegun(s.T())
	before.CloseCrashing()

	after := s.NewEnvWithHome(home)
	after.WaitForState(s.T(), beta, domain.ArrowStateAbsent, wait)
	tc = after.TypedClient(s.T())

	s.assertGone(tc, after, stable)
	s.assertFile(filepath.Join(s.folder(after, beta), "save"), "kept")
	s.Equal(http.StatusAccepted, tc.Install(beta, nil))
	after.WaitForState(s.T(), beta, domain.ArrowStateReady, wait)
}

func (s *SwitchingSuite) TestSwitch_ANameThatIsInTheLibrary_IsUsed() {
	home := s.T().TempDir()
	stable, beta := s.released([]byte(manifest))
	before := s.NewEnvWithHome(home)
	tc := before.TypedClient(s.T())
	s.install(before, tc, stable, nil)
	s.Require().Equal(http.StatusCreated, tc.Add(beta))
	before.Close()

	after := s.NewEnvWithHome(home)
	tc = after.TypedClient(s.T())
	row, status := tc.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	s.Equal(beta, row)
	after.WaitForState(s.T(), beta, domain.ArrowStateReady, wait)
	s.assertGone(tc, after, stable)
	s.assertFile(filepath.Join(s.folder(after, beta), "save"), "kept")
}

func (s *SwitchingSuite) TestSwitch_BothFoldersHaveFiles_KeepsTheOldVersionInstalled() {
	stable, beta := s.released([]byte(manifest))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, beta, nil)
	s.Require().Equal(http.StatusAccepted, tc.Uninstall(beta, nil))
	env.WaitForState(s.T(), beta, domain.ArrowStateAbsent, wait)
	s.install(env, tc, stable, nil)

	_, status := tc.Switch(stable, "beta", nil)

	s.Equal(http.StatusConflict, status)
	detail, _ := tc.GetDetail(stable)
	s.Equal(string(domain.ArrowStateReady), detail.State)
	s.assertFile(filepath.Join(s.folder(env, stable), "save"), "kept")
	s.assertFile(filepath.Join(s.folder(env, beta), "save"), "kept")
}

func (s *SwitchingSuite) heldServer() (url string, asked <-chan struct{}) {
	requests, over := make(chan struct{}, 4), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		requests <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-over:
		}
	}))
	s.T().Cleanup(func() {
		close(over)
		server.Close()
	})
	return server.URL, requests
}

func (s *SwitchingSuite) waitDownload(
	tc *kit.TypedClient,
	ns string,
	state string,
) {
	kit.WaitForDetail(s.T(), tc, ns, "a download that is "+state, wait, func(d dto.ArrowDetailDTO, _ int) bool {
		return d.ActiveRun != nil && slices.ContainsFunc(d.ActiveRun.Steps, func(step dto.StepProgressDTO) bool {
			return step.Download != nil && step.Download.State == state
		})
	})
}

func (s *SwitchingSuite) TestSwitch_WhileADownloadLoadsOrIsPaused_IsRefused() {
	url, asked := s.heldServer()
	stable, beta := s.released(withUpdate(strings.Replace(unreachable, "http://127.0.0.1:1/app", url, 1)))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, nil)
	_, status := tc.Switch(stable, "beta", nil)
	s.Require().Equal(http.StatusAccepted, status)
	<-asked

	s.waitDownload(tc, beta, "loading")
	_, whileLoading := tc.Switch(beta, "stable", nil)
	s.Require().Equal(http.StatusNoContent, env.Client(s.T()).ChangeDownload(beta, `{"paused": true}`))
	s.waitDownload(tc, beta, "paused")
	_, whilePaused := tc.Switch(beta, "stable", nil)
	s.Require().Equal(http.StatusNoContent, env.Client(s.T()).CancelDownload(beta))

	s.Equal(http.StatusUnprocessableEntity, whileLoading)
	s.Equal(http.StatusUnprocessableEntity, whilePaused)
	s.assertOldVersionWorks(env, tc, stable, beta)
}
