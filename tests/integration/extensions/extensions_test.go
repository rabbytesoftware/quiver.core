//go:build integration

package extensions_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const stateDeadline = 120 * time.Second

func TestMain(
	m *testing.M,
) {
	kit.Main(m)
}

type ExtensionsSuite struct {
	kit.IntegrationSuite

	env    *kit.Env
	typed  *kit.TypedClient
	quiver *client.Client
}

func TestExtensionsIntegration(
	t *testing.T,
) {
	suite.Run(t, new(ExtensionsSuite))
}

type refusal struct {
	Code   string         `json:"code"`
	Detail map[string]any `json:"detail"`
}

func (s *ExtensionsSuite) boot() {
	s.env = s.NewEnv()
	s.typed, s.quiver = s.env.TypedClient(s.T()), s.env.CLIClient(s.T())
}

func (s *ExtensionsSuite) publish(
	name string,
	manifest []byte,
) (ns string) {
	s.Repos.Set("quiver-test/"+name, kit.BuildTaggedRepo(s.T(), "v1.0.0", manifest))
	return kit.NSFor("quiver-test/"+name, "stable")
}

func (s *ExtensionsSuite) release(
	name string,
	tag string,
	manifest []byte,
) {
	storer, _ := s.Repos.Get("quiver-test/" + name)
	s.Repos.Mutate(func() { kit.AddTaggedCommitToRepo(s.T(), storer, tag, manifest) })
}

func (s *ExtensionsSuite) add(
	ns string,
) {
	s.Require().Equal(http.StatusCreated, s.typed.Add(ns))
	s.env.WaitForArrow(s.T(), ns, stateDeadline)
}

func (s *ExtensionsSuite) finish(
	ns string,
	method string,
) {
	job := kit.WaitForJob(s.T(), s.quiver, kit.Begin(s.T(), s.quiver, ns, method), kit.Finished)
	s.Require().Equal("done", job.Stage, "%s of %s: %+v", method, ns, job.Failure)
}

func (s *ExtensionsSuite) detail(
	ns string,
) dto.ArrowDetailDTO {
	detail, status := s.typed.GetDetail(ns)
	s.Require().Equal(http.StatusOK, status)
	return detail
}

func (s *ExtensionsSuite) refusalOf(
	response *http.Response,
) (refused refusal) {
	defer func() { s.NoError(response.Body.Close()) }()
	s.Require().Equal(http.StatusUnprocessableEntity, response.StatusCode)
	s.Require().NoError(json.NewDecoder(response.Body).Decode(&refused))
	return refused
}

func (s *ExtensionsSuite) isThere(
	path string,
) bool {
	_, err := os.Stat(path)
	s.Require().True(err == nil || errors.Is(err, fs.ErrNotExist))
	return err == nil
}

func (s *ExtensionsSuite) TestExtensions_FromInstallToTheUninstallOfTheParent() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOns))
	maps := s.publish("ext-maps", addOn("v1.0.0", "maps"))
	skins := s.publish("ext-skins", addOn("v1.0.0", "skins"))
	s.boot()
	for _, ns := range []string{server, maps, skins} {
		s.add(ns)
	}

	alone := s.refusalOf(s.env.Client(s.T()).Install(maps, nil))
	s.Equal("extension_parent_missing", alone.Code)
	s.Equal([]any{"quiver.test/quiver-test/ext-server"}, alone.Detail["namespaces"])

	for _, ns := range []string{server, maps, skins} {
		s.finish(ns, "install")
	}
	folder := s.detail(maps).LastReturn.Variables[domain.VarParentPath]
	s.True(s.isThere(filepath.Join(folder, "maps")))
	s.True(s.isThere(filepath.Join(folder, "skins")))
	s.Equal(server, s.detail(maps).Parent)
	s.Empty(s.detail(server).Parent)

	s.release("ext-server", "v1.1.0", parent("v1.1.0", takingAddOns))
	s.release("ext-maps", "v1.1.0", addOn("v1.1.0", "maps"))
	s.finish(server, "update")
	s.finish(maps, "update")
	s.Equal("v1.1.0", s.detail(server).ResolvedRef)
	s.Equal(server, s.detail(maps).Parent)

	s.release("ext-server", "v1.2.0", parent("v1.2.0", takingOtherAddOns))
	stranding := s.refusalOf(s.env.Client(s.T()).Execute(server, "update", nil))
	s.Equal("extension_not_accepted", stranding.Code)
	s.Equal([]any{maps, skins}, stranding.Detail["namespaces"])
	s.Equal("v1.1.0", s.detail(server).ResolvedRef)

	s.Equal("arrow_installed", s.refusalOf(s.env.Client(s.T()).Remove(server)).Code)

	s.Require().NoError(os.Remove(filepath.Join(folder, "skins")))
	stopped := s.refusalOf(s.env.Client(s.T()).Uninstall(server, nil))
	s.Equal("extension_removal_failed", stopped.Code)
	s.Equal([]any{skins}, stopped.Detail["namespaces"])
	s.Equal([]any{maps}, stopped.Detail["removed"])
	s.NotEmpty(stopped.Detail["message"])
	s.False(s.isThere(filepath.Join(folder, "maps")))
	s.Empty(s.detail(maps).Parent)
	s.Equal(server, s.detail(skins).Parent)
	s.NotEqual(string(domain.ArrowStateAbsent), s.detail(server).State)

	s.Require().NoError(os.WriteFile(filepath.Join(folder, "skins"), nil, 0o600))
	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(server, nil))
	s.Equal(string(domain.ArrowStateAbsent), s.detail(skins).State)
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)

	s.Require().Equal(http.StatusOK, s.typed.Remove(server))
	left, status := s.typed.List()
	s.Require().Equal(http.StatusOK, status)
	s.Empty(left)
}

func (s *ExtensionsSuite) TestExtensions_OneNamedAsAToolNeedsItsParentToo() {
	maps := s.publish("ext-tool", addOn("v1.0.0", "maps"))
	app := s.publish("ext-app", using(maps))
	s.boot()
	s.add(app)

	job := kit.WaitForJob(s.T(), s.quiver, kit.Begin(s.T(), s.quiver, app, "install"), kit.Finished)

	s.Require().NotNil(job.Failure)
	s.Equal("failed", job.Stage)
	s.Equal("extension_parent_missing", job.Failure.Code)
	s.Equal(string(domain.ArrowStateAbsent), s.detail(app).State)
}
