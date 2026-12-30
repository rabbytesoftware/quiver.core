//go:build integration

package opened_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/disk"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	settingAside = `schema: "arrow@v0"
metadata:
  name: Editor
  description: An app whose update puts its folder aside
targets:
  "%OS%/*":
    lifecycle:
      install: &replacing
        - type: fetch
          title: Download
          url: '%URL%'
          to: ${INSTALL_PATH}/download
          timeout: 60s
        - type: portable
          title: Install
          from: ${INSTALL_PATH}/download
          to: ${INSTALL_PATH}/app
          name: %NAME%
          timeout: 60s
      update: *replacing
      uninstall:
        - type: run
          title: Uninstall
          command: echo uninstalled
    expose:
      desktop:
        - name: Editor
          path: '${INSTALL_PATH}/%APP%'
`

	asApp = "QUIVER_TEST_AS_APP"
	key   = "quiver-test/editor"
	wait  = 60 * time.Second

	manifest = `schema: "arrow@v0"
metadata:
  name: Editor
  description: An app a person can open without Quiver
targets:
  "%OS%/*":
    lifecycle:
      install:
        - type: run
          title: Install
          command: '%INSTALL%'
      update:
        - type: run
          title: Update
          command: echo updated
      uninstall:
        - type: run
          title: Uninstall
          command: echo uninstalled
      execute:
        - type: run
          title: Open
          command: '"${ARROW_APP}"'
    expose:
      desktop:
        - name: Editor
          path: '${INSTALL_PATH}/%APP%'
`
)

type app struct {
	command *exec.Cmd
	input   io.Closer
	ended   chan struct{}
}

type OpenedSuite struct {
	kit.IntegrationSuite
	stable string
	beta   string
	env    *kit.Env
	client *kit.TypedClient
}

func TestMain(
	m *testing.M,
) {
	if os.Getenv(asApp) == "" {
		kit.Main(m)
	}
	_, _ = os.Stdout.WriteString("open")
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func TestOpenedIntegration(
	t *testing.T,
) {
	suite.Run(t, new(OpenedSuite))
}

func placed() (exposed, program string) {
	switch goruntime.GOOS {
	case "darwin":
		return "Editor.app", "Editor.app/Contents/MacOS/Editor"
	case "windows":
		return "app/editor.exe", "app/editor.exe"
	}
	return "app/editor", "app/editor"
}

func installing(
	source string,
) string {
	if goruntime.GOOS == "windows" {
		return `mkdir app & copy /y "` + source + `" app\editor.exe`
	}
	_, program := placed()
	return `mkdir -p "` + filepath.Dir(program) + `" && cp "` + source + `" "` + program + `"`
}

func (s *OpenedSuite) SetupTest() {
	own, err := os.Executable()
	s.Require().NoError(err)
	exposed, _ := placed()
	content := []byte(strings.NewReplacer("%OS%", goruntime.GOOS, "%INSTALL%", installing(own), "%APP%", exposed).Replace(manifest))
	storer := kit.BuildTaggedRepo(s.T(), "v1.0.0", content)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v2.0.0-beta.1", append(content, "# beta\n"...))
	s.Repos.Set(key, storer)
	s.stable, s.beta = kit.NSFor(key, "stable"), kit.NSFor(key, "beta")
	s.start(s.T().TempDir())
	s.install()
}

func (s *OpenedSuite) install() {
	s.Require().Equal(http.StatusCreated, s.client.Add(s.stable))
	s.Require().Equal(http.StatusAccepted, s.client.Install(s.stable, nil))
	s.env.WaitForState(s.T(), s.stable, domain.ArrowStateReady, wait)
}

func (s *OpenedSuite) start(
	home string,
) {
	s.T().Setenv(asApp, "1")
	s.env = s.NewEnvWithHome(home)
	s.client = s.env.TypedClient(s.T())
}

func (s *OpenedSuite) executable() string {
	_, program := placed()
	if goruntime.GOOS == "darwin" {
		return filepath.Join(s.env.Home, "Applications", filepath.FromSlash(program))
	}
	root, err := paths.NamespacesAt(s.env.Home)
	s.Require().NoError(err)
	return filepath.Join(root, filepath.FromSlash(s.stable), filepath.FromSlash(program))
}

func (s *OpenedSuite) open() app {
	opened := app{command: exec.Command(s.executable()), ended: make(chan struct{})}
	input, err := opened.command.StdinPipe()
	s.Require().NoError(err)
	opened.input = input
	output, err := opened.command.StdoutPipe()
	s.Require().NoError(err)
	s.Require().NoError(opened.command.Start())
	_, err = io.ReadFull(output, make([]byte, len("open")))
	s.Require().NoError(err)
	go func() {
		defer close(opened.ended)
		_ = opened.command.Wait()
	}()
	s.T().Cleanup(func() {
		_ = opened.input.Close()
		<-opened.ended
	})
	return opened
}

func (s *OpenedSuite) assertShown(
	ns string,
	opened app,
) {
	s.Equal(http.StatusUnprocessableEntity, s.client.Execute(ns, "execute", nil), "no second copy is started")
	s.waitShown(ns, opened)
}

func (s *OpenedSuite) waitShown(
	ns string,
	opened app,
) {
	kit.WaitForDetail(s.T(), s.client, ns, "shown as running", wait, func(detail dto.ArrowDetailDTO, _ int) bool {
		return detail.State == string(domain.ArrowStateRunning) && detail.ActiveRun != nil &&
			detail.ActiveRun.PID == opened.command.Process.Pid && len(detail.ActiveRun.Steps) == 0
	})
}

func (s *OpenedSuite) assertStillOpen(
	opened app,
) {
	select {
	case <-opened.ended:
		s.Fail("the app was ended")
	default:
	}
}

func (s *OpenedSuite) waitInstalled(
	ns string,
	ref string,
) {
	kit.WaitForDetail(s.T(), s.client, ns, "installed at "+ref, wait, func(detail dto.ArrowDetailDTO, status int) bool {
		return status == http.StatusOK && detail.ResolvedRef == ref && detail.Available == nil &&
			detail.LastReturn != nil && detail.LastReturn.Method == domain.MethodUpdate
	})
}

func (s *OpenedSuite) TestOpened_IsShownAndStopEndsIt() {
	opened := s.open()
	s.assertShown(s.stable, opened)

	s.Require().Equal(http.StatusAccepted, s.client.Stop(s.stable))

	<-opened.ended
	s.env.WaitForState(s.T(), s.stable, domain.ArrowStateReady, wait)
}

func (s *OpenedSuite) TestOpened_IsReadyAgainWhenThePersonClosesIt() {
	opened := s.open()
	s.assertShown(s.stable, opened)

	s.Require().NoError(opened.input.Close())

	s.env.WaitForState(s.T(), s.stable, domain.ArrowStateReady, wait)
}

func (s *OpenedSuite) TestOpened_WhileCoreWasAway_IsShownAtItsStart() {
	s.env.Close()
	opened := s.open()

	s.start(s.env.Home)

	s.waitShown(s.stable, opened)
}

func (s *OpenedSuite) TestOpened_AsksForItsOwnUpdate_AndGoesOn() {
	opened := s.open()
	s.assertShown(s.stable, opened)
	storer := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte("schema: none\n"))
	exposed, _ := placed()
	own, err := os.Executable()
	s.Require().NoError(err)
	content := strings.NewReplacer("%OS%", goruntime.GOOS, "%INSTALL%", installing(own), "%APP%", exposed).Replace(manifest)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v1.1.0", []byte(content))
	s.Repos.Set(key, storer)
	_, status := s.client.CheckAvailable(s.stable)
	s.Require().Equal(http.StatusOK, status)

	s.Require().Equal(http.StatusAccepted, s.client.Execute(s.stable, "update", nil))

	s.waitInstalled(s.stable, "v1.1.0")
	s.assertStillOpen(opened)
	s.waitShown(s.stable, opened)
	s.NotContains(s.statesAfterTheUpdate(s.stable), string(domain.ArrowStateReady))
	s.assertShown(s.stable, opened)
}

func (s *OpenedSuite) TestOpened_AsksForItsOwnSwitch_AndIsShownUnderTheNewName() {
	opened := s.open()
	s.assertShown(s.stable, opened)

	row, status := s.client.Switch(s.stable, "beta", nil)

	s.Require().Equal(http.StatusAccepted, status)
	s.Equal(s.beta, row)
	s.waitInstalled(s.beta, "v2.0.0-beta.1")
	s.assertStillOpen(opened)
	s.waitShown(s.beta, opened)
	s.NotContains(s.statesAfterTheUpdate(s.beta), string(domain.ArrowStateReady))
	s.assertShown(s.beta, opened)
}

func (s *OpenedSuite) TestOpened_CanBeUninstalled() {
	opened := s.open()
	s.assertShown(s.stable, opened)

	s.Require().Equal(http.StatusAccepted, s.client.Uninstall(s.stable, nil))

	s.env.WaitForState(s.T(), s.stable, domain.ArrowStateAbsent, wait)
	s.assertStillOpen(opened)
}

func (s *OpenedSuite) measured() disk.UsageDTO {
	status, body := s.client.GetSub(s.stable, "usage")
	s.Require().Equal(http.StatusOK, status)
	var answer struct {
		Data disk.UsageDTO `json:"data"`
	}
	s.Require().NoError(json.Unmarshal(body, &answer))
	return answer.Data
}

func (s *OpenedSuite) TestOpened_ItsProgramBelongsToItsUsage_UntilItIsRemovedByHand() {
	program, err := os.Stat(s.executable())
	s.Require().NoError(err)
	stored := kit.WaitForDetail(s.T(), s.client, s.stable, "the usage after an install", wait,
		func(
			detail dto.ArrowDetailDTO,
			_ int,
		) bool {
			return detail.Usage != nil
		}).Usage

	whole := s.measured()
	s.Require().NoError(os.Remove(s.executable()))
	rest := s.measured()

	s.GreaterOrEqual(whole.Bytes, program.Size())
	s.Equal(disk.UsageDTO{Bytes: stored.Bytes, Files: stored.Files, MeasuredAt: whole.MeasuredAt}, whole)
	s.Equal(disk.UsageDTO{Bytes: whole.Bytes - program.Size(), Files: whole.Files - 1, MeasuredAt: rest.MeasuredAt}, rest)
}

func (s *OpenedSuite) readOutput() (int, output.DTO) {
	response := s.env.Client(s.T()).ReadOutput(s.stable, "")
	defer response.Body.Close()
	var answer struct {
		Data output.DTO `json:"data"`
	}
	s.Require().NoError(json.NewDecoder(response.Body).Decode(&answer))
	return response.StatusCode, answer.Data
}

func (s *OpenedSuite) TestOpened_HasNoOutputOfItsOwn() {
	opened := s.open()
	s.assertShown(s.stable, opened)
	status, _ := s.readOutput()
	s.Equal(http.StatusNotFound, status, "nothing was run by Core")
	s.Require().NoError(opened.input.Close())
	s.env.WaitForState(s.T(), s.stable, domain.ArrowStateReady, wait)

	s.Require().Equal(http.StatusAccepted, s.client.Execute(s.stable, "execute", nil))
	kit.WaitForDetail(s.T(), s.client, s.stable, "a run of Core that is over", wait, func(detail dto.ArrowDetailDTO, _ int) bool {
		return detail.State == string(domain.ArrowStateReady) && detail.LastReturn != nil && len(detail.LastReturn.Steps) == 1
	})
	s.assertShown(s.stable, s.open())

	status, printed := s.readOutput()
	s.Equal(http.StatusOK, status)
	s.Equal("open", printed.Text, "what the last run of Core printed")
	s.False(printed.Running)
}

func (s *OpenedSuite) statesAfterTheUpdate(
	ns string,
) []string {
	history := s.env.StateHistory(ns)
	began := slices.Index(history, string(domain.ArrowStateUpdating))
	s.Require().GreaterOrEqual(began, 0)
	return history[began:]
}

func (s *OpenedSuite) TestOpened_AsksForItsUpdateAtOnce_AndIsShownWhenItsFolderIsPutAside() {
	if goruntime.GOOS == "darwin" {
		s.T().Skip("an app there is a bundle, not a single program")
	}
	own, err := os.Executable()
	s.Require().NoError(err)
	download := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, own) }))
	defer download.Close()
	exposed, _ := placed()
	content := strings.NewReplacer("%OS%", goruntime.GOOS, "%URL%", download.URL, "%APP%", exposed, "%NAME%", filepath.Base(exposed)).Replace(settingAside)
	const key = "quiver-test/setting-aside"
	s.Repos.Set(key, kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(content)))
	s.stable = kit.NSFor(key, "stable")
	s.install()
	next := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(content))
	kit.AddTaggedCommitToRepo(s.T(), next, "v1.1.0", []byte(content+"# next\n"))
	s.Repos.Set(key, next)
	opened := s.open()

	s.Require().Equal(http.StatusAccepted, s.client.Execute(s.stable, "update", nil))

	s.waitInstalled(s.stable, "v1.1.0")
	s.assertStillOpen(opened)
	s.assertShown(s.stable, opened)
}
