//go:build integration

package switching_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	neededKey   = "quiver-test/needed"
	consumerKey = "quiver-test/consumer"

	neededManifest = `schema: arrow@v0
metadata: {name: needed}
targets:
  "*":
    exports: {MARK: ./mark}
    lifecycle:
      install: [{type: run, command: "echo ${REF} > mark", exit_on_failure: true}]
      update: [{type: run, command: "echo ${REF} > mark", exit_on_failure: true}]
      execute: [{type: run, command: "sleep 3600"}]
      stop: [{type: signal, signal: graceful}]
      uninstall: [{type: run, command: "true"}]
`
	readingItsTool = `schema: arrow@v0
metadata: {name: consumer}
targets:
  "*":
    tools: [NEED]
    lifecycle:
      install: [{type: run, command: "cp ${quiver.test/quiver-test/needed.MARK} seen", exit_on_failure: true}]
      update: [{type: run, command: "cp ${quiver.test/quiver-test/needed.MARK} seen", exit_on_failure: true}]
      execute: [{type: run, command: "cp ${quiver.test/quiver-test/needed.MARK} seen", exit_on_failure: true}]
      uninstall: [{type: run, command: "true"}]
`
)

func needing(
	manifest string,
	selector string,
) []byte {
	return []byte(strings.Replace(manifest, "NEED", neededAt(selector), 1))
}

func neededAt(
	selector string,
) string {
	return string(domain.Namespace("quiver.test/" + neededKey).WithRef(selector))
}

func (s *SwitchingSuite) publish(
	consumer []byte,
) (consumerRow string) {
	needed := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(neededManifest))
	kit.AddTaggedCommitToRepo(s.T(), needed, "v2.0.0-beta.1", []byte(neededManifest+"# beta\n"))
	s.Repos.Set(neededKey, needed)
	s.Repos.Set(consumerKey, kit.BuildTaggedRepo(s.T(), "v1.0.0", consumer))
	s.T().Cleanup(func() {
		s.Repos.Delete(neededKey)
		s.Repos.Delete(consumerKey)
	})
	return kit.NSFor(consumerKey, "stable")
}

func (s *SwitchingSuite) installs(
	env *kit.Env,
	tc *kit.TypedClient,
	ns string,
) {
	s.Require().Contains([]int{http.StatusCreated, http.StatusConflict}, tc.Add(ns))
	s.Require().Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, wait)
}

func (s *SwitchingSuite) follows(
	tc *kit.TypedClient,
	from string,
	to string,
	ref string,
) {
	row, status := tc.Switch(neededAt(from), to, nil)
	s.Require().Equal(http.StatusAccepted, status)
	s.Equal(neededAt(to), row)
	s.waitSettled(tc, row, ref)
}

func (s *SwitchingSuite) runs(
	tc *kit.TypedClient,
	ns string,
	method string,
) {
	s.Require().Equal(http.StatusAccepted, tc.Execute(ns, method, nil))
	detail := kit.WaitForDetail(s.T(), tc, ns, method+" ended", wait, func(
		d dto.ArrowDetailDTO,
		_ int,
	) bool {
		return d.ActiveRun == nil && d.LastReturn != nil && d.LastReturn.Method == method
	})
	s.Equal("success", detail.LastReturn.Outcome)
}

func (s *SwitchingSuite) assertRows(
	tc *kit.TypedClient,
	want ...string,
) {
	listed, status := tc.List()
	s.Require().Equal(http.StatusOK, status)
	var rows []string
	for _, arrow := range listed {
		for _, version := range arrow.Versions {
			rows = append(rows, string(domain.Namespace(arrow.Namespace).WithRef(version.Ref)))
		}
	}
	s.ElementsMatch(want, rows)
}

func (s *SwitchingSuite) related(
	tc *kit.TypedClient,
	ns string,
	relation string,
) string {
	status, body := tc.GetSub(ns, relation)
	s.Require().Equal(http.StatusOK, status)
	return string(body)
}

func (s *SwitchingSuite) TestSwitch_NeededWithoutAVersion_ThereAndBack() {
	consumer := s.publish(needing(readingItsTool, ""))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, neededAt("stable"))
	s.Require().Equal(http.StatusCreated, tc.Add(consumer))
	seen := filepath.Join(s.folder(env, consumer), "seen")

	s.follows(tc, "stable", "beta", "v2.0.0-beta.1")
	s.installs(env, tc, consumer)
	s.assertFile(seen, "v2.0.0-beta.1\n")
	s.assertRows(tc, consumer, neededAt("beta"))

	s.follows(tc, "beta", "stable", "v1.0.0")
	s.runs(tc, consumer, domain.MethodExecute)
	s.assertFile(seen, "v1.0.0\n")
	s.Equal(http.StatusOK, tc.Install(consumer, nil))
	s.assertRows(tc, consumer, neededAt("stable"))
	s.Contains(s.related(tc, neededAt("stable"), "dependents"), consumer)
}

func (s *SwitchingSuite) TestSwitch_ANeedThatIsMetAfterwards_IsNoReasonToRefuse() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, neededAt("beta"))
	s.Require().Equal(http.StatusCreated, tc.Add(consumer))

	s.follows(tc, "beta", "stable", "v1.0.0")

	s.installs(env, tc, consumer)
	s.assertRows(tc, consumer, neededAt("stable"))
}

func (s *SwitchingSuite) TestSwitch_ANeedThatWouldBreak_IsRefusedByName() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)

	resp := env.Client(s.T()).Switch(neededAt("stable"), "beta", nil)
	s.Equal(http.StatusUnprocessableEntity, resp.StatusCode)
	code, namespaces := s.refusal(resp)
	s.Equal("dependents_exist", code)
	s.Equal([]string{consumer}, namespaces)
	s.assertRows(tc, consumer, neededAt("stable"))
}

func (s *SwitchingSuite) TestSwitch_OfCore_ANeedWithoutAVersion_NeedsTheRowOfTheNewCore() {
	const core = domain.Namespace("github.com/rabbytesoftware/quiver.core")
	consumer := s.publish([]byte(strings.NewReplacer("NEED", core.String(), neededAt(""), core.String()).Replace(readingItsTool)))
	home := s.T().TempDir()
	before := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home, kit.WithBuild("stable-26.5.1", "aaa", ""))
	s.Require().Equal(http.StatusCreated, before.TypedClient(s.T()).Add(consumer))
	before.Close()

	after := kit.BuildEnv(s.T(), s.Repos, s.CollectionRepos, home, kit.WithBuild("stable-26.5.2", "bbb", "stable"))
	tc := after.TypedClient(s.T())

	s.assertRows(tc, consumer, core.WithRef("stable").String())
	s.Contains(s.related(tc, core.WithRef("stable").String(), "dependents"), consumer)
	s.Contains(s.related(tc, consumer, "dependencies"), `"`+core.String()+`"`)
}

func (s *SwitchingSuite) nextRelease(
	key string,
	content []byte,
) {
	storer, isThere := s.Repos.Get(key)
	s.Require().True(isThere)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v1.1.0", content)
}

func (s *SwitchingSuite) assertState(
	tc *kit.TypedClient,
	ns string,
	want domain.ArrowState,
) {
	detail, status := tc.GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.Equal(string(want), detail.State)
}

func (s *SwitchingSuite) refusal(
	resp *http.Response,
) (code string, namespaces []string) {
	defer resp.Body.Close()
	var refused struct {
		Code   string `json:"code"`
		Detail struct {
			Namespaces []string `json:"namespaces"`
		} `json:"detail"`
	}
	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&refused))
	return refused.Code, refused.Detail.Namespaces
}

func (s *SwitchingSuite) TestUpdate_NeedsAnotherVersion_BringsItAndRetiresTheOldOne() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)
	s.nextRelease(consumerKey, needing(readingItsTool, "beta"))

	s.Require().Equal(http.StatusAccepted, tc.Execute(consumer, domain.MethodUpdate, nil))

	s.waitSettled(tc, consumer, "v1.1.0")
	s.assertFile(filepath.Join(s.folder(env, consumer), "seen"), "v2.0.0-beta.1\n")
	s.Contains(s.related(tc, consumer, "dependencies"), neededAt("beta"))
	env.WaitForState(s.T(), neededAt("stable"), domain.ArrowStateAbsent, wait)
	s.assertState(tc, neededAt("beta"), domain.ArrowStateReady)
}

func (s *SwitchingSuite) TestUpdate_TheOtherVersionCannotBeInstalled_TheOldOneWorksOn() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	broken := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(neededManifest))
	kit.AddTaggedCommitToRepo(s.T(), broken, "v2.0.0-beta.1", []byte(strings.Replace(neededManifest, "echo ${REF} > mark", "false", 1)))
	s.Repos.Set(neededKey, broken)
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)
	for selector, want := range map[string]string{"beta": "internal", "v9.9.9": "invalid_namespace"} {
		s.nextRelease(consumerKey, needing(readingItsTool, selector))

		code, namespaces := s.refusal(env.Client(s.T()).Execute(consumer, domain.MethodUpdate, nil))

		s.Equal(want, code)
		s.Equal([]string{neededAt(selector)}, namespaces)
		s.runs(tc, consumer, domain.MethodExecute)
		s.assertFile(filepath.Join(s.folder(env, consumer), "seen"), "v1.0.0\n")
		s.Contains(s.related(tc, consumer, "dependencies"), neededAt("stable"))
	}
}

func (s *SwitchingSuite) TestUpdate_ItsStepsFail_TheOldNeedStays() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)
	failing := strings.Replace(string(needing(readingItsTool, "beta")), `update: [{type: run, command: "cp`, `update: [{type: run, command: "false || missing`, 1)
	s.nextRelease(consumerKey, []byte(failing))

	s.Require().Equal(http.StatusAccepted, tc.Execute(consumer, domain.MethodUpdate, nil))

	kit.WaitForDetail(s.T(), tc, consumer, "the failed update is over", wait, func(
		d dto.ArrowDetailDTO,
		_ int,
	) bool {
		return d.State == string(domain.ArrowStateOutdated) && d.LastReturn != nil && d.LastReturn.Method == domain.MethodUpdate
	})
	s.assertState(tc, neededAt("stable"), domain.ArrowStateReady)
	s.runs(tc, consumer, domain.MethodExecute)
	s.assertFile(filepath.Join(s.folder(env, consumer), "seen"), "v1.0.0\n")
}

func (s *SwitchingSuite) TestSwitch_ToAReleaseWhoseNeedCannotBeInstalled_TheOldOneWorksOn() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	storer, _ := s.Repos.Get(consumerKey)
	kit.AddTaggedCommitToRepo(s.T(), storer, "v2.0.0-beta.1", needing(readingItsTool, "v9.9.9"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)

	code, namespaces := s.refusal(env.Client(s.T()).Switch(consumer, "beta", nil))

	s.Equal("invalid_namespace", code)
	s.Equal([]string{neededAt("v9.9.9")}, namespaces)
	s.runs(tc, kit.NSFor(consumerKey, "beta"), domain.MethodExecute)
}

func (s *SwitchingSuite) TestUpdate_TheOldNeedRuns_IsStoppedAndRetired() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)
	s.Require().Equal(http.StatusAccepted, tc.Execute(neededAt("stable"), domain.MethodExecute, nil))
	env.WaitForState(s.T(), neededAt("stable"), domain.ArrowStateRunning, wait)
	s.nextRelease(consumerKey, needing(readingItsTool, "beta"))

	s.Require().Equal(http.StatusAccepted, tc.Execute(consumer, domain.MethodUpdate, nil))

	s.waitSettled(tc, consumer, "v1.1.0")
	env.WaitForState(s.T(), neededAt("stable"), domain.ArrowStateAbsent, wait)
}

func (s *SwitchingSuite) TestUpdate_TheOtherVersionHasNeedsOfItsOwn_TheyComeFirst() {
	consumer := s.publish(needing(readingItsTool, "stable"))
	needed := kit.BuildTaggedRepo(s.T(), "v1.0.0", []byte(neededManifest))
	kit.AddTaggedCommitToRepo(s.T(), needed, "v2.0.0-beta.1", []byte(strings.Replace(neededManifest, "    exports:", "    tools: ["+tool+"]\n    exports:", 1)))
	s.Repos.Set(neededKey, needed)
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	s.installs(env, tc, consumer)
	s.nextRelease(consumerKey, needing(readingItsTool, "beta"))

	s.Require().Equal(http.StatusAccepted, tc.Execute(consumer, domain.MethodUpdate, nil))

	s.waitSettled(tc, consumer, "v1.1.0")
	s.assertState(tc, tool, domain.ArrowStateReady)
	s.assertState(tc, neededAt("beta"), domain.ArrowStateReady)
}
