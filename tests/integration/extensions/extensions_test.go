//go:build integration

package extensions_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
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

func (s *ExtensionsSuite) boot(
	opts ...kit.EnvOption,
) {
	s.env = s.NewEnv(opts...)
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

func (s *ExtensionsSuite) searchedOnTheHosts(
	body string,
	expected int,
) (found []string) {
	response := s.env.Client(s.T()).Discover(body)
	defer func() { s.NoError(response.Body.Close()) }()
	s.Require().Equal(http.StatusAccepted, response.StatusCode)
	var started struct {
		Data dto.DiscoveryJobStartedDTO `json:"data"`
	}
	s.Require().NoError(json.NewDecoder(response.Body).Decode(&started))
	stream, err := s.env.Client(s.T()).DialDiscovery(started.Data.JobID)
	s.Require().NoError(err)
	defer func() { s.NoError(stream.Close()) }()
	for range expected {
		var result dto.SearchResultDTO
		s.Require().NoError(stream.ReadJSON(&result))
		found = append(found, describe(result))
	}
	slices.Sort(found)
	return found
}

func (s *ExtensionsSuite) searchedHere(
	parent string,
) (found []string) {
	results, status := s.typed.Search("add", kit.SearchParams{Extends: parent})
	s.Require().Equal(http.StatusOK, status)
	for _, result := range results {
		found = append(found, describe(result))
	}
	slices.Sort(found)
	return found
}

func describe(
	result dto.SearchResultDTO,
) string {
	name, _, _ := strings.Cut(result.Namespace, "@")
	return name + " is an " + result.ExtensionType + " of " + result.Extends
}

func (s *ExtensionsSuite) TestExtensions_FromTheSearchToTheUninstallOfTheParent() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOns))
	maps := s.publish("ext-maps", addOn("v1.0.0", "maps"))
	skins := s.publish("ext-skins", addOn("v1.0.0", "skins"))
	s.publish("ext-odd", addOn("v1.0.0", "a b"))
	s.boot(kit.WithProviders(&searchedHost{
		FakeHost: kit.NewFakeHost(s.T(), nil), topic: "quiver-ext-ext-server", names: []string{"ext-odd", "ext-skins", "ext-maps"},
	}))
	s.add(server)

	found := []string{
		repository("ext-maps") + " is an add-on of " + repository("ext-server"),
		repository("ext-skins") + " is an add-on of " + repository("ext-server"),
	}
	s.Empty(s.searchedHere(repository("ext-server")))
	s.Equal(found, s.searchedOnTheHosts(`{"q":"add","extends":"`+repository("ext-server")+`","type":"add-on"}`, len(found)))
	s.Equal(found, s.searchedHere(repository("ext-server")))
	s.Equal([]extension.AcceptedTypeDTO{{Key: "add-on", Label: "Add-on", Plural: "Add-ons"}}, s.detail(server).Accepts)
	for _, ns := range []string{maps, skins} {
		s.add(ns)
	}
	s.Equal(repository("ext-server"), s.detail(maps).Extends)
	s.Equal("add-on", s.detail(maps).ExtensionType)
	s.Empty(s.detail(maps).Parent)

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

func (s *ExtensionsSuite) TestExtensions_ANameTheShellWouldReadStaysAsWrittenOnUninstall() {
	server := s.publish("ext-server", parent("v1.0.0", takingMarkedAddOns))
	library := s.publish("ext-library", libraryOffering("v1.0.0", "mark"))
	maps := s.publish("ext-marked", markedAddOn(library))
	s.boot()
	for _, ns := range []string{server, maps} {
		s.add(ns)
		s.finish(ns, "install")
	}
	folder := s.detail(maps).LastReturn.Variables[domain.VarParentPath]
	s.release("ext-library", "v1.1.0", libraryOffering("v1.1.0", "mark;touch more"))
	s.finish(library, "update")

	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(maps, nil))
	s.env.WaitForState(s.T(), maps, domain.ArrowStateAbsent, stateDeadline)
	s.Equal([]string{"note the mark: completed", "remove: completed"}, s.stepsOf(maps))
	noted, err := os.ReadFile(filepath.Join(folder, "noted"))
	s.Require().NoError(err)
	s.Equal("${quiver.test/quiver-test/ext-library.MARK}\n", string(noted))
	s.False(s.isThere(filepath.Join(folder, "maps")))

	s.finish(maps, "install")
	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(server, nil))
	s.Equal(string(domain.ArrowStateAbsent), s.detail(maps).State)
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)
}

func (s *ExtensionsSuite) TestExtensions_OneThatRunsIsStoppedAndGoesWithItsParent() {
	server := s.publish("ext-server", parent("v1.0.0", takingRunningAddOns))
	bridge := s.publish("ext-bridge", runningAddOn())
	s.boot()
	for _, ns := range []string{server, bridge} {
		s.add(ns)
		s.finish(ns, "install")
	}
	folder := s.detail(bridge).LastReturn.Variables[domain.VarParentPath]
	s.Require().Equal(http.StatusAccepted, s.typed.Execute(bridge, "execute", nil))
	s.env.WaitForState(s.T(), bridge, domain.ArrowStateRunning, stateDeadline)

	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(server, nil))

	s.Equal(string(domain.ArrowStateAbsent), s.detail(bridge).State)
	s.False(s.isThere(filepath.Join(folder, "bridge")))
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)
}

func (s *ExtensionsSuite) TestExtensions_ACancelledInstallLeavesOnlyTheRowThatWasAdded() {
	files := kit.NewFileServer(s.T())
	url, release := files.ServeHalf("file.bin", []byte("a file that takes long"))
	defer release()
	server := s.publish("ext-server", parent("v1.0.0", takingMarkedAddOns))
	library := s.publish("ext-library", libraryOffering("v1.0.0", "mark"))
	app := s.publish("ext-app", using(server))
	slow := s.publish("ext-slow", fetching(url))
	maps := s.publish("ext-marked", markedAddOn(library))
	s.boot()
	for _, ns := range []string{app, slow, maps} {
		s.add(ns)
	}
	s.finish(app, "install")
	s.Require().False(s.detail(server).UserInstalled)
	kit.Begin(s.T(), s.quiver, slow, "install")
	waiting := kit.Begin(s.T(), s.quiver, maps, "install")

	s.Require().NoError(s.quiver.CancelDownload(s.T().Context(), waiting))

	s.False(s.detail(server).UserInstalled)
	rows, status := s.typed.List()
	s.Require().Equal(http.StatusOK, status)
	s.Len(rows, len([]string{server, app, slow, maps}))
	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(app, nil))
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)
}

func (s *ExtensionsSuite) stepsOf(
	ns string,
) (steps []string) {
	last := s.detail(ns).LastReturn
	s.Require().NotNil(last)
	for _, step := range last.Steps {
		steps = append(steps, step.Title+": "+step.Status)
	}
	return steps
}

func (s *ExtensionsSuite) TestExtensions_OneNamedAsAToolIsRefusedAlsoWithItsParent() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOns))
	maps := s.publish("ext-tool", addOn("v1.0.0", "maps"))
	app := s.publish("ext-app", using(maps))
	s.boot()
	s.add(server)
	s.add(app)

	for _, arrange := range []func(){func() {}, func() { s.finish(server, "install") }} {
		arrange()
		job := kit.WaitForJob(s.T(), s.quiver, kit.Begin(s.T(), s.quiver, app, "install"), kit.Finished)

		s.Require().NotNil(job.Failure)
		s.Equal("failed", job.Stage)
		s.Equal("extension_parent_missing", job.Failure.Code)
		s.Equal(string(domain.ArrowStateAbsent), s.detail(app).State)
	}
	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(server, nil))
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)
}

func (s *ExtensionsSuite) resolved(
	ns string,
) (installed string, ahead string) {
	detail := s.detail(ns)
	if detail.Available == nil {
		return detail.ResolvedRef, ""
	}
	return detail.ResolvedRef, detail.Available.Ref
}

func (s *ExtensionsSuite) TestExtensions_TheNewestReleaseThatFitsIsTaken() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOns))
	maps := s.publish("ext-maps", addOn("v1.0.0", "maps"))
	skins := s.publish("ext-skins", addOn("v1.0.0", "skins"))
	s.boot()
	s.add(server)
	s.add(skins)
	s.finish(server, "install")

	s.release("ext-maps", "v1.1.0", addOn("v1.1.0", "roads"))
	s.release("ext-maps", "v1.2.0", addOn("v1.2.0", "a b"))
	s.add(maps)
	installed, ahead := s.resolved(maps)
	s.Equal([]string{"v1.1.0", ""}, []string{installed, ahead})

	s.release("ext-skins", "v1.1.0", addOn("v1.1.0", "paint"))
	s.release("ext-skins", "v1.2.0", addOn("v1.2.0", "a b"))
	s.typed.CheckAvailable(skins)
	s.finish(skins, "install")
	installed, ahead = s.resolved(skins)
	s.Equal([]string{"v1.1.0", ""}, []string{installed, ahead})
	s.True(s.isThere(filepath.Join(s.detail(skins).LastReturn.Variables[domain.VarParentPath], "paint")))

	s.release("ext-skins", "v1.3.0", addOn("v1.3.0", "brush"))
	s.release("ext-skins", "v1.4.0", addOn("v1.4.0", "a b"))
	s.finish(skins, "update")
	installed, ahead = s.resolved(skins)
	s.Equal([]string{"v1.3.0", ""}, []string{installed, ahead})
	s.Equal(http.StatusOK, s.typed.Execute(skins, "update", nil))

	s.publish("ext-odd", addOn("v1.0.0", "a b"))
	refused := s.refusalOf(s.env.Client(s.T()).Add(kit.NSFor("quiver-test/ext-odd", "stable")))
	s.Equal("extension_not_accepted", refused.Code)
}

func (s *ExtensionsSuite) TestExtensions_AFolderTheShellReadsIsNoPartOfACommand() {
	const tag = "v1.0.0;touch${IFS}made-by-a-name"
	s.Repos.Set("quiver-test/ext-server", kit.BuildTaggedRepo(s.T(), tag, parent("v1.0.0", takingAddOns)))
	server := kit.NSFor("quiver-test/ext-server", tag)
	maps := s.publish("ext-maps", addOn("v1.0.0", "maps"))
	s.boot()
	s.add(server)
	s.add(maps)
	s.finish(server, "install")

	refused := s.refusalOf(s.env.Client(s.T()).Install(maps, nil))

	s.Equal("extension_not_accepted", refused.Code)
	problem := refused.Detail["problems"].([]any)[0].(map[string]any)
	s.Equal("value_not_plain", problem["rule"])
	s.Equal(string(domain.ArrowStateAbsent), s.detail(maps).State)
}

func (s *ExtensionsSuite) TestExtensions_OneThatUsesItsParentAsAToolGoesWithIt() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOnsWithTools))
	bridge := s.publish("ext-bridge", addOnWithTool("bridge", kit.NSFor("quiver-test/ext-server", "stable")))
	s.boot()
	for _, ns := range []string{server, bridge} {
		s.add(ns)
		s.finish(ns, "install")
	}

	s.Require().Equal(http.StatusAccepted, s.typed.Uninstall(server, nil))
	s.Equal(string(domain.ArrowStateAbsent), s.detail(bridge).State)
	s.env.WaitForState(s.T(), server, domain.ArrowStateAbsent, stateDeadline)

	s.Require().Equal(http.StatusOK, s.typed.Remove(server))
	left, status := s.typed.List()
	s.Require().Equal(http.StatusOK, status)
	s.Empty(left)
}

func (s *ExtensionsSuite) TestExtensions_AnAdoptedVersionThatStrandsOneIsRefused() {
	server := s.publish("ext-server", parent("v1.0.0", takingAddOns))
	maps := s.publish("ext-maps", addOn("v1.0.0", "maps"))
	s.boot()
	for _, ns := range []string{server, maps} {
		s.add(ns)
		s.finish(ns, "install")
	}
	s.release("ext-server", "v1.1.0", parent("v1.1.0", takingOtherAddOns))
	s.release("ext-server", "v1.2.0", parent("v1.2.0", takingAddOns))

	refused := s.refusalOf(s.env.Client(s.T()).Adopt(server, "v1.1.0"))
	s.Equal("extension_not_accepted", refused.Code)
	s.Equal([]any{maps}, refused.Detail["namespaces"])
	s.Equal("v1.0.0", s.detail(server).ResolvedRef)

	response := s.env.Client(s.T()).Adopt(server, "v1.2.0")
	s.Require().NoError(response.Body.Close())
	s.Equal("v1.2.0", s.detail(server).ResolvedRef)
}
