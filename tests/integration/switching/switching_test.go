//go:build integration

package switching_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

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
    tools:
      - quiver.test/quiver-test/tool-a@v1
    lifecycle:
      install:
        - type: run
          command: echo "${GREETING} ${api}" > "${WORKDIR}/installed-${REF}"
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

func (s *SwitchingSuite) TestSwitch_AnInstalledArrow_KeepsItsFolder() {
	stable, beta := s.released([]byte(manifest))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.install(env, tc, stable, map[string]string{"GREETING": "ahoy"})

	row, status := tc.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	s.Equal(beta, row)
	env.WaitForState(s.T(), beta, domain.ArrowStateReady, wait)
	s.assertGone(tc, env, stable)
	s.assertFile(filepath.Join(s.folder(env, beta), "save"), "kept")
	s.assertFile(filepath.Join(s.folder(env, beta), "installed-v1.0.0"), "ahoy 9310\n")
	s.assertFile(filepath.Join(s.folder(env, beta), "installed-v2.0.0-beta.1"), "ahoy 9310\n")
	s.NotContains(env.StateHistory(tool), string(domain.ArrowStateUninstalling))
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

func (s *SwitchingSuite) TestSwitch_CoreEndsDuringTheUninstall_IsFinishedByAskingAgain() {
	home, held := s.T().TempDir(), kit.NewHeldStep(s.T())
	stable, beta := s.released([]byte(manifest))
	before := s.NewEnvWithHome(home)
	tc := before.TypedClient(s.T())
	s.install(before, tc, stable, held.Vars())
	s.Require().Equal(http.StatusCreated, tc.Add(beta))
	s.Require().Equal(http.StatusAccepted, tc.Uninstall(stable, nil))
	held.WaitBegun(s.T())
	before.CloseCrashing()

	after := s.NewEnvWithHome(home)
	after.WaitForState(s.T(), stable, domain.ArrowStateAbsent, wait)
	tc = after.TypedClient(s.T())
	row, status := tc.Switch(stable, "beta", nil)

	s.Require().Equal(http.StatusOK, status)
	s.Equal(beta, row)
	s.assertGone(tc, after, stable)
	s.assertFile(filepath.Join(s.folder(after, beta), "save"), "kept")
	s.Equal(http.StatusAccepted, tc.Install(beta, nil))
	after.WaitForState(s.T(), beta, domain.ArrowStateReady, wait)
}

func (s *SwitchingSuite) TestSwitch_CoreEndsBeforeTheUninstall_IsFinishedByAskingAgain() {
	home := s.T().TempDir()
	stable, beta := s.released([]byte(manifest))
	before := s.NewEnvWithHome(home)
	tc := before.TypedClient(s.T())
	s.install(before, tc, stable, nil)
	s.Require().Equal(http.StatusCreated, tc.Add(beta))
	before.CloseCrashing()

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
